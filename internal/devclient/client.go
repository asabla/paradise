// Package devclient calls the explicit API or runtime selected by a developer.
package devclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	strict "sigs.k8s.io/json"
)

type Endpoint struct {
	URL       string `json:"url"`
	TokenFile string `json:"tokenFile"`
	CAFile    string `json:"caFile,omitempty"`
}
type Context struct {
	Inspection map[string]Endpoint            `json:"inspection,omitempty"`
	Project    string                         `json:"project"`
	API        Endpoint                       `json:"api"`
	Runtimes   map[string]map[string]Endpoint `json:"runtimes,omitempty"`
}
type Config struct {
	Current  string             `json:"currentContext"`
	Contexts map[string]Context `json:"contexts"`
}
type Error struct {
	Message string `json:"message,omitempty"`
	Code    string `json:"code"`
	Status  int    `json:"status,omitempty"`
	Exit    int    `json:"-"`
}

func (e *Error) Error() string { return e.Code }

func ReadFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("file cannot be read within the size limit")
	}
	return data, nil
}

func Load(file, name string) (Context, error) {
	raw, err := ReadFile(file, 1<<20)
	if err != nil {
		return Context{}, errors.New("cannot read context file")
	}
	var c Config
	if problems, err := strict.UnmarshalStrict(raw, &c); err != nil || len(problems) > 0 {
		return Context{}, errors.New("invalid context file")
	}
	if name == "" {
		name = c.Current
	}
	ctx, ok := c.Contexts[name]
	if name == "" || !ok {
		return Context{}, errors.New("unknown context")
	}
	resolve := func(e Endpoint) Endpoint {
		for _, p := range []*string{&e.TokenFile, &e.CAFile} {
			if *p != "" && !filepath.IsAbs(*p) {
				*p = filepath.Join(filepath.Dir(file), *p)
			}
		}
		return e
	}
	ctx.API = resolve(ctx.API)
	for project, endpoint := range ctx.Inspection {
		ctx.Inspection[project] = resolve(endpoint)
	}
	for _, project := range ctx.Runtimes {
		for agent, endpoint := range project {
			project[agent] = resolve(endpoint)
		}
	}
	return ctx, nil
}

func Call(ctx context.Context, e Endpoint, method, route string, query url.Values, data []byte) (*http.Response, error) {
	return request(ctx, e, method, route, query, data, nil)
}

func Deploy(ctx context.Context, e Endpoint, route string, data []byte, dry bool, uid, version string) (*http.Response, error) {
	q := url.Values{}
	if dry {
		q.Set("dryRun", "true")
	}
	h := http.Header{}
	if uid == "" {
		h.Set("If-None-Match", "*")
	} else {
		h.Set("X-Agent-UID", uid)
		h.Set("If-Match", `"`+version+`"`)
	}
	return request(ctx, e, http.MethodPut, route, q, data, h)
}

func request(ctx context.Context, e Endpoint, method, route string, query url.Values, data []byte, conditions http.Header) (*http.Response, error) {
	u, err := url.Parse(e.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.RawPath != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())) {
		return nil, errors.New("endpoint requires HTTPS or a literal loopback address")
	}
	token, err := ReadFile(e.TokenFile, 32<<10)
	if err != nil {
		return nil, errors.New("cannot read endpoint token")
	}
	bearer := strings.TrimSpace(string(token))
	if bearer == "" || strings.ContainsAny(bearer, " \t\r\n") {
		return nil, errors.New("invalid endpoint token")
	}
	u.Path = strings.TrimRight(u.Path, "/") + route
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("invalid endpoint request")
	}
	for key, values := range conditions {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	if len(data) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DisableKeepAlives = true
	transport.ResponseHeaderTimeout = 35 * time.Second
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if e.CAFile != "" {
		raw, err := ReadFile(e.CAFile, 1<<20)
		roots := x509.NewCertPool()
		if err != nil || !roots.AppendCertsFromPEM(raw) {
			return nil, errors.New("invalid endpoint CA")
		}
		transport.TLSClientConfig.RootCAs = roots
	}
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, &Error{Code: "unavailable", Exit: 5}
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	res.Body.Close()
	e2 := Error{Code: "remote_error", Status: res.StatusCode, Exit: 5}
	switch res.StatusCode {
	case 400, 413, 422:
		e2.Code, e2.Exit = "invalid_request", 2
	case 401:
		e2.Code, e2.Exit = "authentication_required", 3
	case 403:
		e2.Code, e2.Exit = "forbidden", 3
	case 404:
		e2.Code, e2.Exit = "not_found", 4
	case 409, 410, 412:
		e2.Code, e2.Exit = "conflict", 4
	case 429:
		e2.Code = "rate_limited"
	case 502, 503, 504:
		e2.Code = "unavailable"
	}
	return nil, &e2
}

func JSON(out io.Writer, res *http.Response) error {
	if res.StatusCode == http.StatusNoContent {
		_, err := fmt.Fprintln(out, `{"accepted":true}`)
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 || !json.Valid(raw) {
		return &Error{Code: "invalid_response", Exit: 5}
	}
	return json.NewEncoder(out).Encode(json.RawMessage(raw))
}
