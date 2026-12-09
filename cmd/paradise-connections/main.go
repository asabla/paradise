// Command paradise-connections provides access to operator-registered MCP services.
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/asabla/paradise/internal/connections"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
)

func main() {
	var service connections.Service
	flag.StringVar(&service.Project, "project", "", "project bound to the service")
	flag.StringVar(&service.Database, "database", "", "project audit login file")
	flag.StringVar(&service.Registry, "registry", "", "approved project connection configuration")
	listen := flag.String("listen", "127.0.0.1:8443", "TLS listener")
	cert := flag.String("tls-cert-file", "", "server certificate")
	key := flag.String("tls-key-file", "", "server private key")
	issuer := flag.String("issuer", "", "trusted OIDC issuer")
	audience := flag.String("audience", "", "required connection service audience")
	policy := flag.String("project-policy", "", "project assignment file")
	flag.Parse()
	if service.Project == "" || service.Database == "" || service.Registry == "" || *cert == "" || *key == "" {
		log.Fatal("configure the project, audit database, registry and TLS identity")
	}
	var err error
	service.Policy, err = project.OpenPolicy(*policy, *issuer)
	if err != nil {
		log.Fatal(err)
	}
	if _, err = service.Policy.ProvisioningNamespace(service.Project); err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	v, err := identity.Discover(ctx, *issuer, *audience)
	cancel()
	if err != nil {
		log.Fatal(err)
	}
	server := http.Server{Addr: *listen, Handler: v.Authenticated(service.Handler()), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 20 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}}
	log.Fatal(server.ListenAndServeTLS(*cert, *key))
}
