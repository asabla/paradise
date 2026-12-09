package runtimehost

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/asabla/paradise/internal/project"
	"github.com/google/uuid"
)

type textPart struct {
	Text      string `json:"text"`
	MediaType string `json:"mediaType,omitempty"`
}
type a2aRequest struct {
	Message struct {
		ID      string     `json:"messageId"`
		Context string     `json:"contextId,omitempty"`
		Role    string     `json:"role"`
		Parts   []textPart `json:"parts"`
	} `json:"message"`
	Configuration struct {
		ReturnImmediately bool     `json:"returnImmediately"`
		Modes             []string `json:"acceptedOutputModes"`
		History           *int     `json:"historyLength"`
	} `json:"configuration,omitempty"`
}

func textTurn(text string) json.RawMessage {
	raw, _ := json.Marshal(struct {
		Value string `json:"value"`
	}{text})
	return raw
}

func a2aFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errMissing):
		a2aProblem(w, 404, "task-not-found")
	case errors.Is(err, errTransition):
		a2aProblem(w, 400, "task-not-cancelable")
	case errors.Is(err, project.ErrDenied):
		a2aProblem(w, 403, "access-denied")
	case errors.Is(err, context.DeadlineExceeded):
		a2aProblem(w, 504, "request-timeout")
	default:
		runError(w, err)
	}
}
func (h host) a2aSend(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r, project.Run)
	if !ok {
		return
	}
	var in a2aRequest
	if !body(w, r, &in) {
		return
	}
	m := in.Message
	if m.ID == "" || len(m.ID) > 256 || m.Role != "ROLE_USER" || len(m.Parts) != 1 || m.Parts[0].Text == "" || (m.Parts[0].MediaType != "" && m.Parts[0].MediaType != "text/plain") || (in.Configuration.History != nil && *in.Configuration.History < 0) {
		a2aProblem(w, 400, "content-type-not-supported")
		return
	}
	if modes := in.Configuration.Modes; len(modes) > 0 {
		found := false
		for _, mode := range modes {
			if mode == "text/plain" {
				found = true
			}
		}
		if !found {
			a2aProblem(w, 400, "content-type-not-supported")
			return
		}
	}
	if m.Context != "" {
		if _, err := uuid.Parse(m.Context); err != nil {
			a2aProblem(w, 404, "task-not-found")
			return
		}
	}
	s, err := h.engine.submit(r.Context(), caller, Invocation{Profile: "session", Session: m.Context, Input: textTurn(m.Parts[0].Text)})
	if err != nil {
		a2aFailure(w, err)
		return
	}
	if r.URL.Path == "/a2a/message:stream" {
		h.a2aStream(w, r, caller, s)
		return
	}
	if !in.Configuration.ReturnImmediately {
		err = h.observeClient(r, caller, s.ID, func(current Status) (bool, error) { s = current; return current.State != "running", nil })
		if err != nil {
			a2aFailure(w, err)
			return
		}
	}
	respond(w, 200, map[string]any{"task": taskView(s)})
}

func taskView(s Status) map[string]any {
	state := map[string]string{"running": "WORKING", "paused": "INPUT_REQUIRED", "completed": "COMPLETED", "cancelled": "CANCELED", "failed": "FAILED"}[s.State]
	task := map[string]any{"id": s.ID, "contextId": s.Session, "status": map[string]string{"state": "TASK_STATE_" + state}}
	if s.State == "completed" {
		var out struct {
			Value *string `json:"value"`
		}
		if json.Unmarshal(s.Result, &out) == nil && out.Value != nil {
			task["artifacts"] = []any{map[string]any{"artifactId": s.ID, "parts": []textPart{{Text: *out.Value}}}}
		} else {
			task["status"] = map[string]string{"state": "TASK_STATE_FAILED"}
		}
	}
	return task
}

func (h host) a2aTask(w http.ResponseWriter, r *http.Request) {
	id, action, _ := strings.Cut(r.PathValue("action"), ":")
	caller, ok := h.caller(w, r, project.Run)
	if !ok {
		return
	}
	if _, err := uuid.Parse(id); err != nil {
		a2aProblem(w, 404, "task-not-found")
		return
	}
	s, err := h.engine.status(caller, id)
	if err != nil || s.Profile != "session" {
		a2aProblem(w, 404, "task-not-found")
		return
	}
	switch {
	case action == "" && r.Method == "GET":
		respond(w, 200, taskView(s))
	case action == "subscribe" && (r.Method == "GET" || r.Method == "POST"):
		if s.State != "running" && s.State != "paused" {
			a2aProblem(w, 400, "unsupported-operation")
			return
		}
		h.a2aStream(w, r, caller, s)
	case action == "cancel" && r.Method == "POST":
		if _, ok := h.caller(w, r, project.Stop); !ok {
			return
		}
		if r.ContentLength != 0 {
			var empty struct{}
			if !body(w, r, &empty) {
				return
			}
		}
		if err := h.engine.cancelRun(caller, id); err != nil {
			a2aFailure(w, err)
			return
		}
		s, err = h.engine.status(caller, id)
		if err != nil {
			a2aFailure(w, err)
			return
		}
		respond(w, 200, taskView(s))
	default:
		a2aProblem(w, 400, "unsupported-operation")
	}
}

func (h host) a2aStream(w http.ResponseWriter, r *http.Request, caller scope, s Status) {
	w.Header().Set("Content-Type", "text/event-stream")
	if sendFrame(w, map[string]any{"task": taskView(s)}) != nil || (s.State != "paused" && s.State != "running") {
		return
	}
	last := s.State
	// A dropped connection never fabricates a terminal state. GetTask recovers it.
	_ = h.observeClient(r, caller, s.ID, func(current Status) (bool, error) {
		if current.State == last {
			return false, nil
		}
		last = current.State
		task := taskView(current)
		if artifacts, ok := task["artifacts"].([]any); ok {
			if err := sendFrame(w, map[string]any{"artifactUpdate": map[string]any{"taskId": s.ID, "contextId": s.Session, "artifact": artifacts[0], "lastChunk": true}}); err != nil {
				return false, err
			}
		}
		err := sendFrame(w, map[string]any{"statusUpdate": map[string]any{"taskId": s.ID, "contextId": s.Session, "status": task["status"]}})
		return current.State != "paused" && current.State != "running", err
	})
}
