// Command paradise-settings serves the operator's isolated project settings portal.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/audit"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/portal"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"log"
	"net"
	"net/http"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"time"
)

func run() error {
	var s portal.Settings
	flag.StringVar(&s.Issuer, "issuer", "", "trusted OIDC issuer")
	flag.StringVar(&s.Project, "project", "", "project whose membership may be managed")
	flag.StringVar(&s.Namespace, "policy-namespace", "", "namespace containing the policy ConfigMap")
	flag.StringVar(&s.ConfigMap, "policy-configmap", "", "ConfigMap with the projects.json key")
	flag.StringVar(&s.AdminSubjectFile, "admin-subject-file", "", "operator-controlled file containing one administrator subject")
	flag.StringVar(&s.Origin, "origin", "", "exact external settings origin")
	flag.StringVar(&s.ReaderFile, "audit-reader", "", "restricted project audit reader connection file")
	audience := flag.String("audience", "", "dedicated administrator audience")
	writer := flag.String("audit-writer", "", "restricted lifecycle writer connection file")
	address := flag.String("listen", "127.0.0.1:8094", "server address")
	kubeconfig := flag.String("kubeconfig", "", "development Kubernetes configuration")
	cert := flag.String("tls-cert-file", "", "listener certificate")
	key := flag.String("tls-key-file", "", "listener private key")
	flag.Parse()
	host, _, err := net.SplitHostPort(*address)
	if err != nil || ((*cert == "") != (*key == "")) || (*cert == "" && !net.ParseIP(host).IsLoopback()) {
		return errors.New("use a TLS listener or a loopback address")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	verifier, err := identity.Discover(ctx, s.Issuer, *audience)
	if err != nil {
		return err
	}
	s.Audit, err = audit.Open(ctx, *writer)
	if err != nil {
		return err
	}
	defer s.Audit.Close()
	var cfg *rest.Config
	if *kubeconfig != "" {
		cfg, err = clientcmd.BuildConfigFromFlags("", *kubeconfig)
	} else {
		cfg, err = rest.InClusterConfig()
	}
	if err != nil {
		return err
	}
	scheme := runtime.NewScheme()
	if err = core.AddToScheme(scheme); err != nil {
		return err
	}
	if err = agents.AddToScheme(scheme); err != nil {
		return err
	}
	s.Client, err = client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return err
	}
	if err = s.Init(); err != nil {
		return err
	}
	mux := http.NewServeMux()
	secured := verifier.Authenticated(&s)
	mux.Handle("GET /settings/{project}", secured)
	mux.Handle("POST /settings/{project}", secured)
	mux.Handle("/", portal.Handler())
	srv := http.Server{Addr: *address, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}}
	if *cert != "" {
		return srv.ListenAndServeTLS(*cert, *key)
	}
	return srv.ListenAndServe()
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
