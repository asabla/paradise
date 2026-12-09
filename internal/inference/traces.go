package inference

import (
	"context"
	"errors"
	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"github.com/asabla/paradise/internal/identity"
	"github.com/asabla/paradise/internal/routing"
	"github.com/asabla/paradise/internal/tracereporter"
	"github.com/google/uuid"
	"net/http"
	"strconv"
	"time"
)

type runObserver struct {
	database string
	reporter *tracereporter.Reporter
}

func (g *Gateway) EnableRunTraces(database, origin, ca, cert, key string) error {
	if database == "" {
		return errors.New("project run lookup credential required")
	}
	reporter, err := tracereporter.Open(origin, ca, cert, key)
	if err != nil {
		return err
	}
	g.traces = &runObserver{database, reporter}
	return nil
}

func (g *Gateway) bindRun(r *http.Request) (*telemetry.Binding, int) {
	ids := r.Header.Values("X-Paradise-Run-ID")
	if len(ids) == 0 {
		return nil, 0
	}
	id, err := uuid.Parse(ids[0])
	if len(ids) != 1 || err != nil || id == uuid.Nil || id.String() != ids[0] {
		return nil, 400
	}
	if g.traces == nil {
		return nil, 503
	}
	principal, ok := identity.Caller(r.Context())
	if !ok {
		return nil, 403
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	b, err := routing.TraceBinding(ctx, g.traces.database, g.Project, id.String(), principal)
	if errors.Is(err, routing.ErrRunNotFound) {
		return nil, 404
	}
	if err != nil {
		return nil, 503
	}
	return &b, 0
}

func (o *runObserver) report(w http.ResponseWriter, r *http.Request, b telemetry.Binding, start, end time.Time, outcome string, usage *modelUsage) {
	obs := telemetry.Observation{Operation: "chat", Outcome: outcome, Start: strconv.FormatInt(start.UnixNano(), 10), End: strconv.FormatInt(end.UnixNano(), 10), Claims: map[string]string{"paradise.project.name": b.Project, "paradise.run.id": b.RunID}}
	if usage != nil && (usage.Input != nil || usage.Output != nil) {
		obs.Usage = &telemetry.TokenUsage{Input: usage.Input, Output: usage.Output}
	}
	// Finish the measurement even if the caller cancelled the model request.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	link, err := o.reporter.Report(ctx, b.Project, b.RunID, r.Header.Get("Authorization"), b.TraceID, obs)
	switch {
	case err != nil:
		w.Header().Set("X-Paradise-Observation", "unavailable")
	case link == nil:
		w.Header().Set("X-Paradise-Observation", "unsampled")
	default:
		w.Header().Set("X-Paradise-Observation", "recorded")
		w.Header().Set("X-Paradise-Trace-ID", link.TraceID)
		w.Header().Set("X-Paradise-Span-ID", link.SpanID)
	}
}
