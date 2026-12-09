package connections

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func fixture(t *testing.T) (*httptest.Server, string, *atomic.Int32) {
	t.Helper()
	var secret [24]byte
	rand.Read(secret[:])
	token := hex.EncodeToString(secret[:])
	calls := new(atomic.Int32)
	srv := mcp.NewServer(&mcp.Implementation{Name: "published-hours", Version: "1"}, nil)
	srv.AddTool(&mcp.Tool{Name: toolName, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, InputSchema: InputSchema(), OutputSchema: OutputSchema()}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct {
			Day string `json:"weekday"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
			return nil, err
		}
		value := "09:00-17:00"
		if in.Day == "sun" || in.Day == "sat" {
			value = "closed"
		}
		calls.Add(1)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: value}}, StructuredContent: map[string]string{"hours": value}}, nil
	})
	mcpHTTP := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" || r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(403)
			return
		}
		mcpHTTP.ServeHTTP(w, r)
	}))
	t.Cleanup(remote.Close)
	return remote, token, calls
}
func fixtureRegistry(t *testing.T, remote *httptest.Server, token string, approval bool) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string][]byte{"ca.pem": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: remote.Certificate().Raw}), "remote.token": []byte(token)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(dir, "registry.json")
	config := registry{Version: "paradise.connections/v1", Project: "alpha", Entries: []Entry{{Name: "office", Endpoint: remote.URL + "/mcp", CA: "ca.pem", Token: "remote.token", Approval: approval}}}
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	return file
}
func TestRealMCPSession(t *testing.T) {
	remote, token, calls := fixture(t)
	file := fixtureRegistry(t, remote, token, false)
	entries, err := load(file, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	entry := entries[0]
	for _, day := range []string{"mon", "sun"} {
		hours, err := entry.call(t.Context(), day)
		if err != nil {
			t.Fatal(err)
		}
		if (day == "mon" && hours != "09:00-17:00") || (day == "sun" && hours != "closed") {
			t.Fatal("unexpected published hours")
		}
	}
	if err := os.WriteFile(entry.Token, []byte("revoked"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := entry.call(t.Context(), "mon"); err == nil {
		t.Fatal("revoked credential called remote tool")
	}
	if calls.Load() != 2 {
		t.Fatalf("remote executed %d calls", calls.Load())
	}
	if _, err = load(file, "other"); err == nil {
		t.Fatal("foreign registry accepted")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cfg registry
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Entries[0].Endpoint = "http://localhost/mcp"
	raw, err = json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = load(file, "alpha"); err == nil {
		t.Fatal("insecure endpoint accepted")
	}
}
