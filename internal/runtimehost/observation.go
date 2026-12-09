package runtimehost

import (
	"net/http"
	"strconv"

	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"github.com/asabla/paradise/internal/project"
)

func (e *Engine) interval(owner scope, run string) (telemetry.Observation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, err := e.lookup(owner, run, true)
	if err != nil {
		return telemetry.Observation{}, err
	}
	return r.observation()
}
func (r *record) observation() (telemetry.Observation, error) {
	if !r.terminal() || r.endedAt.IsZero() {
		return telemetry.Observation{}, errTransition
	}
	outcome := r.State
	if outcome == "completed" {
		outcome = "succeeded"
	}
	claims := map[string]string{"paradise.run.id": r.ID, "paradise.project.name": r.owner.project}
	if r.Session != "" {
		claims["paradise.session.id"] = r.Session
	}
	return telemetry.Observation{Operation: "invoke_agent", Outcome: outcome,
		Start: strconv.FormatInt(r.startedAt.UnixNano(), 10), End: strconv.FormatInt(r.endedAt.UnixNano(), 10), Claims: claims}, nil
}
func (h host) observation(w http.ResponseWriter, r *http.Request) {
	owner, ok := h.caller(w, r, project.Run)
	if !ok {
		return
	}
	span, err := h.engine.interval(owner, r.PathValue("id"))
	if err != nil {
		runError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, span)
}
