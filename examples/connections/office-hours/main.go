// A read-only MCP service for exercising the Paradise connection profile on synthetic data.
package main

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/asabla/paradise/internal/connections"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func lookup(_ context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var in struct {
		Day string `json:"weekday"`
	}
	if json.Unmarshal(r.Params.Arguments, &in) != nil || !slices.Contains([]string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}, in.Day) {
		return nil, errors.New("invalid weekday")
	}
	hours := "09:00-17:00"
	if in.Day == "sat" || in.Day == "sun" {
		hours = "closed"
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: hours}}, StructuredContent: map[string]string{"hours": hours}}, nil
}
func main() {
	address := flag.String("listen", "127.0.0.1:9443", "HTTPS listen address")
	token := flag.String("token-file", "", "dedicated connection credential file")
	cert := flag.String("cert", "", "TLS server certificate")
	key := flag.String("key", "", "TLS private key")
	flag.Parse()
	if *token == "" || *cert == "" || *key == "" {
		log.Fatal("configure a token file and TLS identity")
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "office-hours", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "get_business_hours", InputSchema: connections.InputSchema(), OutputSchema: connections.OutputSchema(), Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, lookup)
	protocol := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) {
		raw, err := os.ReadFile(*token)
		expected := strings.TrimSpace(string(raw))
		if err != nil || expected == "" {
			w.WriteHeader(503)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+expected)) != 1 {
			w.WriteHeader(401)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		protocol.ServeHTTP(w, r)
	})
	server := http.Server{Addr: *address, Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 10 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}}
	log.Fatal(server.ListenAndServeTLS(*cert, *key))
}
