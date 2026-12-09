package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/traceingress"
)

func run() error {
	var c traceingress.Config
	flag.StringVar(&c.Project, "project", "", "project served by this ingress")
	flag.StringVar(&c.Domain, "trust-domain", "", "expected SPIFFE trust domain")
	flag.StringVar(&c.Database, "database", "", "project trace lookup database connection file")
	flag.StringVar(&c.Collector, "collector", "", "private collector OTLP/HTTP trace URL")
	issuer := flag.String("issuer", "", "trusted Keycloak issuer")
	audience := flag.String("audience", "", "required bearer audience")
	policy := flag.String("project-policy", "", "project policy file")
	ca := flag.String("reporter-ca", "", "PEM CA trusted to issue reporter client certificates")
	cert := flag.String("tls-cert-file", "", "server certificate")
	key := flag.String("tls-key-file", "", "server key")
	listen := flag.String("listen", "127.0.0.1:8443", "HTTPS listener")
	flag.Parse()
	roots := x509.NewCertPool()
	pem, err := os.ReadFile(*ca)
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return errors.New("valid reporter CA required")
	}
	c.Policy, err = project.OpenPolicy(*policy, *issuer)
	if err != nil {
		return err
	}
	c.Verifier, err = identity.Discover(context.Background(), *issuer, *audience)
	if err != nil {
		return err
	}
	handler, err := traceingress.New(c)
	if err != nil {
		return err
	}
	srv := http.Server{Addr: *listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots}}
	return srv.ListenAndServeTLS(*cert, *key)
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
