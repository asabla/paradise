// The reference runtime executes a local echo fixture for protocol conformance.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/project"
	"github.com/asabla/paradise/internal/runtimehost"
)

func echo(ctx context.Context, input, previous json.RawMessage, control *runtimehost.Control) (json.RawMessage, error) {
	var request struct {
		Value           string `json:"value"`
		RequireApproval bool   `json:"requireApproval"`
	}
	if err := json.Unmarshal(input, &request); err != nil {
		return nil, err
	}
	if request.RequireApproval {
		ok, err := control.AwaitApproval(ctx)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("approval denied")
		}
	}
	value, err := json.Marshal(request.Value)
	if err != nil {
		return nil, err
	}
	if err := control.Emit(value); err != nil {
		return nil, err
	}
	var last struct {
		Value string `json:"value"`
	}
	if len(previous) > 0 {
		if err := json.Unmarshal(previous, &last); err != nil {
			return nil, err
		}
	}
	return json.Marshal(struct {
		Value    string `json:"value"`
		Previous string `json:"previous,omitempty"`
	}{request.Value, last.Value})
}
func main() {
	issuer := flag.String("issuer", "", "trusted Keycloak realm issuer")
	audience := flag.String("audience", "", "required reference runtime token audience")
	path := flag.String("project-policy", "", "project assignments file")
	listen := flag.String("listen", "127.0.0.1:3101", "HTTP listen address")
	capacity := flag.Int("runs-per-project", 0, "maximum retained runs per project")
	history := flag.Int("events-per-run", 0, "maximum retained events per run")
	socket := flag.String("framework-socket", "", "optional local framework worker Unix socket")
	lifetime := flag.Duration("framework-timeout", 5*time.Minute, "maximum framework invocation duration including approval")
	flag.Parse()
	p, err := project.OpenPolicy(*path, *issuer)
	if err != nil {
		log.Fatal(err)
	}
	var execute runtimehost.Executor = echo
	if *socket != "" {
		execute, err = runtimehost.FrameworkExecutor(*socket, *lifetime)
		if err != nil {
			log.Fatal(err)
		}
	}
	e, err := runtimehost.New(*capacity, *history, execute)
	if err != nil {
		log.Fatal(err)
	}
	v, err := identity.Discover(context.Background(), *issuer, *audience)
	if err != nil {
		log.Fatal(err)
	}
	srv := http.Server{Addr: *listen, Handler: runtimehost.Handler(e, v, p), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
