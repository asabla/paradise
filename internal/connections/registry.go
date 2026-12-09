// Package connections exposes the reviewed read-only business-hours MCP profile.
package connections

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/util/validation"
	strict "sigs.k8s.io/json"
)

const protocol = "2026-07-28"
const toolName = "get_business_hours"

var days = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
var hours = regexp.MustCompile(`^(closed|([01][0-9]|2[0-3]):[0-5][0-9]-([01][0-9]|2[0-3]):[0-5][0-9])$`)

type Entry struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	CA       string `json:"caFile"`
	Token    string `json:"tokenFile"`
	Approval bool   `json:"approvalRequired"`
}
type registry struct {
	Version string  `json:"version"`
	Project string  `json:"project"`
	Entries []Entry `json:"connections"`
}
type connection struct {
	Entry
	root     *x509.CertPool
	revision string
}

func boundedFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("invalid connection configuration")
	}
	return b, nil
}
func load(file, project string) ([]connection, error) {
	b, err := boundedFile(file, 64<<10)
	if err != nil {
		return nil, err
	}
	var cfg registry
	issues, err := strict.UnmarshalStrict(b, &cfg)
	if err != nil || len(issues) > 0 || cfg.Project != project || cfg.Version != "paradise.connections/v1" || len(cfg.Entries) > 32 {
		return nil, errors.New("invalid connection registry")
	}
	out := make([]connection, 0, len(cfg.Entries))
	seen := map[string]bool{}
	for _, entry := range cfg.Entries {
		u, err := url.Parse(entry.Endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "/mcp" || u.RawQuery != "" || u.Fragment != "" || u.String() != entry.Endpoint || len(validation.IsDNS1123Label(entry.Name)) > 0 || seen[entry.Name] || !filepath.IsLocal(entry.CA) || !filepath.IsLocal(entry.Token) {
			return nil, errors.New("invalid connection entry")
		}
		seen[entry.Name] = true
		ca, err := boundedFile(filepath.Join(filepath.Dir(file), entry.CA), 1<<20)
		if err != nil {
			return nil, err
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(ca) {
			return nil, errors.New("invalid connection CA")
		}
		reviewed, _ := json.Marshal(struct {
			Entry                   Entry
			CA                      [32]byte
			Project, Protocol, Tool string
		}{entry, sha256.Sum256(ca), project, protocol, toolName})
		hash := sha256.Sum256(reviewed)
		entry.Token = filepath.Join(filepath.Dir(file), entry.Token)
		out = append(out, connection{entry, roots, hex.EncodeToString(hash[:])})
	}
	return out, nil
}

type scopedTransport struct {
	next            http.RoundTripper
	endpoint, token string
}

func (t scopedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.String() != t.endpoint || r.Method != "POST" {
		return nil, errors.New("unregistered connection operation")
	}
	req := r.Clone(r.Context())
	req.Header.Set("Authorization", "Bearer "+t.token)
	res, err := t.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	// Each stateless MCP reply is bounded before it reaches the protocol decoder.
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
	if err != nil || len(raw) > 64<<10 {
		return nil, errors.New("invalid MCP reply size")
	}
	res.Body = io.NopCloser(bytes.NewReader(raw))
	return res, nil
}

func schema(field string, values map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{field: values}, "required": []string{field}, "additionalProperties": false}
}
func InputSchema() map[string]any {
	return schema("weekday", map[string]any{"type": "string", "enum": days})
}
func OutputSchema() map[string]any {
	return schema("hours", map[string]any{"type": "string", "pattern": hours.String()})
}
func sameSchema(value, expected any) bool {
	a, err := json.Marshal(value)
	if err != nil {
		return false
	}
	b, err := json.Marshal(expected)
	if err != nil {
		return false
	}
	var left, right any
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}
func (c connection) call(ctx context.Context, day string) (string, error) {
	raw, err := boundedFile(c.Token, 16<<10)
	token := strings.TrimSpace(string(raw))
	if err != nil || token == "" || strings.ContainsAny(token, "\r\n \t") {
		return "", errors.New("connection credential unavailable")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: c.root}, DisableKeepAlives: true, ResponseHeaderTimeout: 5 * time.Second, MaxResponseHeaderBytes: 16 << 10}
	httpClient := &http.Client{Transport: scopedTransport{tr, c.Endpoint, token}, Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	cl := mcp.NewClient(&mcp.Implementation{Name: "paradise-connections", Version: "0.5"}, &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}})
	session, err := cl.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: c.Endpoint, HTTPClient: httpClient, MaxRetries: -1, DisableStandaloneSSE: true}, &mcp.ClientSessionOptions{ProtocolVersion: protocol})
	if err != nil {
		return "", err
	}
	defer session.Close()
	info := session.InitializeResult()
	if info == nil || info.ProtocolVersion != protocol {
		return "", errors.New("unapproved MCP protocol")
	}
	list, err := session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		return "", err
	}
	// This credential is dedicated to a service with exactly the one reviewed capability.
	if len(list.Tools) != 1 || list.NextCursor != "" {
		return "", errors.New("unexpected MCP tool catalog")
	}
	t := list.Tools[0]
	if t == nil || t.Name != toolName || t.Annotations == nil || !t.Annotations.ReadOnlyHint || !sameSchema(t.InputSchema, InputSchema()) || !sameSchema(t.OutputSchema, OutputSchema()) {
		return "", errors.New("MCP tool differs from reviewed contract")
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: toolName, Arguments: map[string]string{"weekday": day}})
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(result.StructuredContent)
	var out struct {
		Hours string `json:"hours"`
	}
	issues, decode := strict.UnmarshalStrict(data, &out)
	if result.IsError || err != nil || decode != nil || len(issues) > 0 || !hours.MatchString(out.Hours) {
		return "", fmt.Errorf("invalid %s result", toolName)
	}
	return out.Hours, nil
}
