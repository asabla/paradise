// Command paradise-tool-server serves the approved workspace document capability.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"path/filepath"
	"time"

	agents "github.com/asabla/paradise/api/v1alpha1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	"github.com/asabla/paradise/internal/sandbox"
	"github.com/asabla/paradise/internal/tracereporter"
	"github.com/google/uuid"
	core "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func run() error {
	var s sandbox.Documents
	flag.StringVar(&s.Native.Binary, "openshell", "", "absolute path to the pinned openshell binary")
	flag.StringVar(&s.Native.Gateway, "gateway", "", "operator-provisioned gateway profile")
	flag.StringVar(&s.Native.Workspace, "workspace", "", "project OpenShell namespace")
	flag.StringVar(&s.Project, "project", "", "project name")
	flag.StringVar(&s.Database, "database", "", "project run lookup login file")
	trace := flag.String("trace-origin", "", "private reporter ingress HTTPS origin")
	traceCA := flag.String("trace-ca", "", "private reporter server CA")
	reporterCert := flag.String("reporter-cert", "", "sandbox observation reporter certificate")
	reporterKey := flag.String("reporter-key", "", "sandbox observation reporter key")
	policy := flag.String("project-policy", "", "administrator-controlled project grants")
	issuer := flag.String("issuer", "", "trusted issuer")
	audience := flag.String("audience", "", "tool server audience")
	cert := flag.String("tls-cert-file", "", "server certificate")
	key := flag.String("tls-key-file", "", "server private key")
	listen := flag.String("listen", "127.0.0.1:8443", "HTTPS listen address")
	flag.Parse()
	if !filepath.IsAbs(s.Native.Binary) || len(validation.IsDNS1123Label(s.Native.Gateway)) != 0 || len(validation.IsDNS1123Label(s.Native.Workspace)) != 0 || s.Database == "" || *cert == "" || *key == "" {
		return errors.New("configure a project database, TLS identity and an explicit native workspace")
	}
	reporter, err := tracereporter.Open(*trace, *traceCA, *reporterCert, *reporterKey)
	if err != nil {
		return err
	}
	s.Policy, err = project.OpenPolicy(*policy, *issuer)
	if err != nil {
		return err
	}
	if _, err = s.Policy.ProvisioningNamespace(s.Project); err != nil {
		return err
	}
	v, err := identity.Discover(context.Background(), *issuer, *audience)
	if err != nil {
		return err
	}
	cfg, err := ctrl.GetConfig()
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
	s.Reader, err = client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	capacity := make(chan struct{}, 8)
	mux.HandleFunc("POST /v1/projects/{project}/runs/{run}/tools/document-digest", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("project") != s.Project {
			w.WriteHeader(403)
			return
		}
		id, err := uuid.Parse(r.PathValue("run"))
		if err != nil || id == uuid.Nil || id.String() != r.PathValue("run") || r.ContentLength != 0 || len(r.TransferEncoding) != 0 || r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		select {
		case capacity <- struct{}{}:
			defer func() { <-capacity }()
		default:
			w.WriteHeader(429)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		result, err := s.Measure(ctx, id.String(), r.Header.Get("X-Paradise-Session"), r.Header.Get("X-Workspace-UID"))
		switch {
		case errors.Is(err, project.ErrDenied):
			w.WriteHeader(403)
		case errors.Is(err, routing.ErrRunNotFound), errors.Is(err, sandbox.ErrDocumentMissing):
			w.WriteHeader(404)
		case err != nil:
			w.WriteHeader(503)
		default:
			link, err := reporter.Report(ctx, s.Project, id.String(), r.Header.Get("Authorization"), result.TraceID, result.Observation)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"digest": result.Digest, "trace": link})
		}
	})
	srv := http.Server{Addr: *listen, Handler: v.Authenticated(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}}
	return srv.ListenAndServeTLS(*cert, *key)
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
