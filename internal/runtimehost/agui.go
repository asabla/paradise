package runtimehost

import (
	"encoding/json"
	"net/http"

	"github.com/asabla/paradise/internal/project"
)

type uiInput struct {
	Thread   string `json:"threadId"`
	Run      string `json:"runId"`
	Version  string `json:"protocolVersion,omitempty"`
	Messages []struct {
		ID      string `json:"id"`
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	Tools   []json.RawMessage          `json:"tools"`
	Context []json.RawMessage          `json:"context"`
	State   map[string]json.RawMessage `json:"state"`
	Props   map[string]json.RawMessage `json:"forwardedProps"`
}

// Client thread and run IDs are presentation identifiers, never storage keys.
func (h host) uiRun(w http.ResponseWriter, r *http.Request) {
	caller, ok := h.caller(w, r, project.Run)
	if !ok {
		return
	}
	var in uiInput
	if !body(w, r, &in) {
		return
	}
	if r.URL.RawQuery != "" || (in.Version != "" && in.Version != "1.0") || in.Thread == "" || len(in.Thread) > 256 || in.Run == "" || len(in.Run) > 256 || len(in.Tools)+len(in.Context)+len(in.State)+len(in.Props) != 0 ||
		len(in.Messages) != 1 || in.Messages[0].ID == "" || len(in.Messages[0].ID) > 256 || in.Messages[0].Role != "user" || in.Messages[0].Content == "" {
		problem(w, 400, "unsupported_ui_input")
		return
	}
	s, err := h.engine.submit(r.Context(), caller, Invocation{Profile: "service", Input: textTurn(in.Messages[0].Content)})
	if err != nil {
		runError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Paradise-Run-ID", s.ID)
	if sendFrame(w, map[string]string{"type": "RUN_STARTED", "threadId": in.Thread, "runId": in.Run, "protocolVersion": "1.0"}) != nil {
		return
	}
	_ = h.observeClient(r, caller, s.ID, func(current Status) (bool, error) {
		switch current.State {
		case "running":
			return false, nil
		case "completed":
			var result struct {
				Value *string `json:"value"`
			}
			if json.Unmarshal(current.Result, &result) != nil || result.Value == nil {
				return true, sendFrame(w, map[string]string{"type": "RUN_ERROR", "message": "Agent returned an unsupported result.", "code": "invalid_result"})
			}
			for _, event := range []map[string]string{
				{"type": "TEXT_MESSAGE_START", "messageId": s.ID, "role": "assistant"},
				{"type": "TEXT_MESSAGE_CONTENT", "messageId": s.ID, "delta": *result.Value},
				{"type": "TEXT_MESSAGE_END", "messageId": s.ID},
			} {
				if err := sendFrame(w, event); err != nil {
					return true, err
				}
			}
			return true, sendFrame(w, map[string]string{"type": "RUN_FINISHED", "threadId": in.Thread, "runId": in.Run})
		case "cancelled":
			return true, sendFrame(w, map[string]any{"type": "RUN_FINISHED", "threadId": in.Thread, "runId": in.Run, "outcome": map[string]string{"type": "cancelled"}})
		default:
			return true, sendFrame(w, map[string]string{"type": "RUN_ERROR", "message": "Inspect the runtime run for its state.", "code": current.State})
		}
	})
}
