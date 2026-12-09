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

	"github.com/asabla/paradise/internal/feedback"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/traceingress"
)

func run() error {
	var c traceingress.Config
	flag.StringVar(&c.Project, "project", "", "project served by this ingress")
	flag.StringVar(&c.Domain, "trust-domain", "", "expected SPIFFE trust domain")
	flag.StringVar(&c.Database, "database", "", "project trace lookup database connection file")
	flag.StringVar(&c.Collector, "collector", "", "private collector OTLP/HTTP trace URL (optional with --inspect)")
	issuer := flag.String("issuer", "", "trusted Keycloak issuer")
	audience := flag.String("audience", "", "required bearer audience")
	policy := flag.String("project-policy", "", "project policy file")
	ca := flag.String("reporter-ca", "", "PEM CA trusted to issue reporter client certificates")
	cert := flag.String("tls-cert-file", "", "server certificate")
	key := flag.String("tls-key-file", "", "server key")
	listen := flag.String("listen", "127.0.0.1:8443", "HTTPS listener")
	annotations := flag.Bool("feedback", false, "serve owner-consented annotations with the dedicated feedback login")
	reader := flag.Bool("read-only", false, "serve audited owner-scoped trace reads with the dedicated reader login")
	flag.BoolVar(&c.Inspect, "inspect", false, "apply the project sampling and inspection policy before exporting")
	var judge feedback.Judge
	flag.StringVar(&judge.Origin, "judge-gateway", "", "approved project model gateway origin")
	flag.StringVar(&judge.CA, "judge-ca", "", "private model gateway CA")
	flag.StringVar(&judge.Token, "judge-token-file", "", "project model service credential file")
	flag.StringVar(&judge.Model, "judge-model", "", "approved model alias")
	flag.StringVar(&judge.Weights, "judge-weights", "", "approved weight manifest SHA-256 digest")
	flag.Parse()
	var configured *feedback.Judge
	if judge.Origin != "" || judge.CA != "" || judge.Token != "" || judge.Model != "" || judge.Weights != "" {
		if !*annotations {
			return errors.New("model judgments require feedback mode")
		}
		if err := judge.Configure(); err != nil {
			return err
		}
		configured = &judge
	}
	if *cert == "" || *key == "" {
		return errors.New("configure the listener TLS certificate and key")
	}
	var err error
	c.Policy, err = project.OpenPolicy(*policy, *issuer)
	if err != nil {
		return err
	}
	c.Verifier, err = identity.Discover(context.Background(), *issuer, *audience)
	if err != nil {
		return err
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13}
	var handler http.Handler
	if *reader || *annotations {
		if (*reader && *annotations) || c.Inspect || c.Collector != "" || *ca != "" {
			return errors.New("each access mode requires a separate listener and database login")
		}
		if *annotations {
			handler, err = feedback.Handler(c.Verifier, c.Policy, c.Project, c.Database, configured)
		} else {
			handler, err = traceingress.Reader(c.Verifier, c.Policy, c.Project, c.Database)
		}
	} else {
		roots := x509.NewCertPool()
		pem, readErr := os.ReadFile(*ca)
		if readErr != nil || !roots.AppendCertsFromPEM(pem) {
			return errors.New("valid reporter CA required")
		}
		tlsConfig.ClientAuth, tlsConfig.ClientCAs = tls.RequireAndVerifyClientCert, roots
		handler, err = traceingress.New(c)
	}
	if err != nil {
		return err
	}
	srv := http.Server{Addr: *listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, TLSConfig: tlsConfig}
	if configured != nil {
		srv.WriteTimeout = 55 * time.Second
	}
	return srv.ListenAndServeTLS(*cert, *key)
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
