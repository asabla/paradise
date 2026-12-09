// Package traceingress authenticates the observer and run owner before exporting a content-free span.
package traceingress

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/routing"
	"github.com/google/uuid"
	"k8s.io/apimachinery/pkg/util/validation"
)

type Config struct {
	Inspect                              bool
	Project, Database, Domain, Collector string
	Policy                               *project.Policy
	Verifier                             *identity.Verifier
}
type ingress struct {
	Config
	client   *http.Client
	capacity chan struct{}
}

func New(c Config) (http.Handler, error) {
	if !c.Inspect || c.Collector != "" {
		dest, err := url.Parse(c.Collector)
		if err != nil || dest.Hostname() == "" || dest.User != nil || dest.RawQuery != "" || dest.Fragment != "" || dest.Path != "/v1/traces" || (dest.Scheme != "https" && !(dest.Scheme == "http" && net.ParseIP(dest.Hostname()).IsLoopback())) {
			return nil, errors.New("configure an HTTPS collector OTLP trace endpoint or an explicit loopback test endpoint")
		}
	}
	if len(validation.IsDNS1123Subdomain(c.Domain)) != 0 || len(validation.IsDNS1123Label(c.Project)) != 0 || c.Policy == nil || c.Verifier == nil || c.Database == "" {
		return nil, errors.New("invalid trace ingress configuration")
	}
	if _, err := c.Policy.ProvisioningNamespace(c.Project); err != nil {
		return nil, err
	}
	s := ingress{c, &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, make(chan struct{}, 16)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/projects/{project}/runs/{run}/observations", s.observe)
	return c.Verifier.Authenticated(mux), nil
}
func (s ingress) source(r *http.Request) string {
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.PeerCertificates) == 0 {
		return ""
	}
	uris := r.TLS.PeerCertificates[0].URIs
	if len(uris) != 1 {
		return ""
	}
	for _, v := range []string{"runtime", "inference", "sandbox"} {
		if uris[0].String() == "spiffe://"+s.Domain+"/projects/"+s.Project+"/telemetry/"+v {
			return v
		}
	}
	return ""
}
func (s ingress) observe(w http.ResponseWriter, r *http.Request) {
	source := s.source(r)
	if source == "" || r.PathValue("project") != s.Project {
		w.WriteHeader(403)
		return
	}
	if _, err := s.Policy.Authorize(r.Context(), s.Project, project.Run); err != nil {
		if errors.Is(err, project.ErrDenied) {
			w.WriteHeader(403)
		} else {
			w.WriteHeader(503)
		}
		return
	}
	run := r.PathValue("run")
	u, err := uuid.Parse(run)
	if err != nil || u == uuid.Nil || u.String() != run {
		w.WriteHeader(400)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if err != nil {
		w.WriteHeader(413)
		return
	}
	select {
	case s.capacity <- struct{}{}:
		defer func() { <-s.capacity }()
	default:
		w.WriteHeader(429)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	p, _ := identity.Caller(ctx)
	b, err := routing.TraceBinding(ctx, s.Database, s.Project, run, p)
	if errors.Is(err, routing.ErrRunNotFound) {
		w.WriteHeader(404)
		return
	}
	if err != nil {
		w.WriteHeader(503)
		return
	}
	b.Source = source
	if source != "runtime" {
		b.ParentSpanID = b.SpanID
		var id [8]byte
		rand.Read(id[:])
		b.SpanID = hex.EncodeToString(id[:])
	}
	var store *routing.Store
	var category *string
	if s.Inspect {
		key, parseErr := uuid.Parse(r.Header.Get("Idempotency-Key"))
		if parseErr != nil || key == uuid.Nil || key.String() != r.Header.Get("Idempotency-Key") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if source != "runtime" {
			b.SpanID = observationID(source, run, key)
		}
		store, err = routing.Open(ctx, s.Database, s.Project)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer store.Close(ctx)
		labels, err := store.AllowedCapture(ctx)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		body, category, err = redactCapture(body, labels)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	span, err := telemetry.BindSpan(b, body)
	if err != nil {
		w.WriteHeader(400)
		return
	}
	if store != nil {
		keep, err := store.KeepSpan(ctx, b, p, span, category)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if !keep {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if s.Collector != "" {
		if err := s.export(ctx, span); err != nil {
			w.WriteHeader(503)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(telemetry.Link{TraceID: b.TraceID, SpanID: b.SpanID})
}

func (s ingress) export(ctx context.Context, span telemetry.Span) error {
	data, err := json.Marshal(map[string]any{"resourceSpans": []any{map[string]any{
		"scopeSpans": []any{map[string]any{"scope": map[string]string{"name": "paradise.telemetry", "version": "1"}, "spans": []telemetry.Span{span}}},
	}}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Collector, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("collector refused span")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8193))
	if err != nil || len(raw) > 8192 {
		return errors.New("invalid collector response")
	}
	var ack struct {
		Partial struct {
			Rejected json.RawMessage `json:"rejectedSpans"`
			Message  string          `json:"errorMessage"`
		} `json:"partialSuccess"`
	}
	if len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '{' || json.Unmarshal(raw, &ack) != nil {
		return errors.New("invalid collector acknowledgement")
	}
	if ack.Partial.Message != "" || (len(ack.Partial.Rejected) > 0 && strings.Trim(string(ack.Partial.Rejected), "\"") != "0") {
		return errors.New("collector did not accept the complete span")
	}
	return nil
}
