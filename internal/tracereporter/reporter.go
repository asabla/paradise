// Package tracereporter sends measured intervals to the private project ingress.
package tracereporter

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"

	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"github.com/google/uuid"
)

type Reporter struct {
	origin string
	client *http.Client
}

func Open(origin, ca, cert, key string) (*Reporter, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.Fragment != "" || u.RawQuery != "" {
		return nil, errors.New("configure a private HTTPS trace origin")
	}
	raw, err := os.ReadFile(ca)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(raw) {
		return nil, errors.New("invalid private trace CA")
	}
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{pair}}}
	return &Reporter{origin: origin, client: &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

var spanID = regexp.MustCompile("^[a-f0-9]{16}$")

func (r *Reporter) Report(ctx context.Context, project, run, authorization, trace string, observed telemetry.Observation) (*telemetry.Link, error) {
	raw, err := json.Marshal(observed)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.origin+"/v1/projects/"+url.PathEscape(project)+"/runs/"+url.PathEscape(run)+"/observations", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", uuid.NewString())
	response, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == 204 {
		return nil, nil
	}
	if response.StatusCode != 200 {
		return nil, errors.New("trace observation unavailable")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1025))
	var link telemetry.Link
	if err != nil || len(body) > 1024 || json.Unmarshal(body, &link) != nil || link.TraceID != trace || !spanID.MatchString(link.SpanID) {
		return nil, errors.New("invalid trace acknowledgement")
	}
	return &link, nil
}
