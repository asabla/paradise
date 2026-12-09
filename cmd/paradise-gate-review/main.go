// Command paradise-gate-review accepts release reviews from verified project operators.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	strict "sigs.k8s.io/json"
)

var referenceID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$")

type service struct {
	project, database string
	policy            *project.Policy
}

func (s service) review(w http.ResponseWriter, r *http.Request) {
	if s.project != r.PathValue("project") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if _, err := s.policy.Authorize(ctx, s.project, project.ReviewRelease); err != nil {
		if errors.Is(err, project.ErrDenied) {
			http.Error(w, "forbidden", http.StatusForbidden)
		} else {
			http.Error(w, "project policy unavailable", http.StatusServiceUnavailable)
		}
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil || id.String() != r.PathValue("id") || r.URL.RawQuery != "" {
		http.Error(w, "invalid review", http.StatusBadRequest)
		return
	}
	var review struct {
		Action    string `json:"action"`
		Reference string `json:"reference"`
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
	if err != nil {
		http.Error(w, "invalid review", http.StatusBadRequest)
		return
	}
	issues, err := strict.UnmarshalStrict(data, &review)
	if err != nil || len(issues) > 0 || !referenceID.MatchString(review.Reference) || (review.Action != "approve" && review.Action != "reject" && review.Action != "override") {
		http.Error(w, "invalid review", http.StatusBadRequest)
		return
	}
	db, err := routing.Open(ctx, s.database, s.project)
	if err != nil {
		http.Error(w, "review database unavailable", http.StatusServiceUnavailable)
		return
	}
	defer db.Close(ctx)
	principal, _ := identity.Caller(ctx)
	if err = db.ReviewGate(ctx, id.String(), principal.Issuer, principal.Subject, review.Action, review.Reference); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "P0002" {
			http.Error(w, "unavailable decision or reviewer", http.StatusForbidden)
			return
		}
		if errors.As(err, &pg) && pg.Code == "P0001" {
			http.Error(w, "review conflicts with the gate", http.StatusConflict)
			return
		}
		http.Error(w, "review database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func run() error {
	var s service
	issuer := flag.String("issuer", "", "trusted Keycloak issuer")
	audience := flag.String("audience", "", "required token audience")
	path := flag.String("project-policy", "", "project membership configuration")
	flag.StringVar(&s.project, "project", "", "configured project")
	flag.StringVar(&s.database, "database", "", "project review login file")
	listen := flag.String("listen", "127.0.0.1:3106", "review endpoint")
	cert := flag.String("tls-cert-file", "", "TLS certificate")
	key := flag.String("tls-key-file", "", "TLS private key")
	flag.Parse()
	host, _, err := net.SplitHostPort(*listen)
	if err != nil || (*cert == "") != (*key == "") || (*cert == "" && !net.ParseIP(host).IsLoopback()) {
		return errors.New("review endpoint requires TLS or a loopback listener")
	}
	s.policy, err = project.OpenPolicy(*path, *issuer)
	if err != nil {
		return err
	}
	if _, err = s.policy.ProvisioningNamespace(s.project); err != nil {
		return err
	}
	verifier, err := identity.Discover(context.Background(), *issuer, *audience)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/projects/{project}/release-gates/{id}/reviews", s.review)
	server := http.Server{Addr: *listen, Handler: verifier.Authenticated(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 12 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	if *cert != "" {
		return server.ListenAndServeTLS(*cert, *key)
	}
	return server.ListenAndServe()
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
