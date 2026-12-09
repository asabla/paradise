package devclient

import (
	"bufio"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

// Events verifies each SSE envelope before emitting an individual JSON record.
func Events(out io.Writer, res *http.Response, cursor uint64) error {
	invalid := &Error{Code: "invalid_event_stream", Exit: 5}
	media, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || media != "text/event-stream" {
		return invalid
	}
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(make([]byte, 4096), 256<<10)
	var id, kind, body string
	terminal := false
	for lines.Scan() {
		line := lines.Text()
		if strings.HasPrefix(line, ":") {
			continue
		}
		if line != "" {
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				return invalid
			}
			switch key {
			case "id":
				if id != "" {
					return invalid
				}
				id = strings.TrimPrefix(value, " ")
			case "event":
				if kind != "" {
					return invalid
				}
				kind = strings.TrimPrefix(value, " ")
			case "data":
				if body != "" {
					return invalid
				}
				body = strings.TrimPrefix(value, " ")
			default:
				return invalid
			}
			continue
		}
		if kind == "error" {
			var problem struct{ Code string }
			if json.Unmarshal([]byte(body), &problem) == nil && problem.Code == "cursor_expired" {
				return &Error{Code: "cursor_expired", Exit: 4}
			}
			return invalid
		}
		if id == "" && kind == "" && body == "" {
			continue
		}
		var event struct {
			Sequence uint64 `json:"sequence"`
			Type     string `json:"type"`
		}
		if terminal || json.Unmarshal([]byte(body), &event) != nil || event.Type != kind || event.Sequence != cursor+1 || id != strconv.FormatUint(event.Sequence, 10) {
			return invalid
		}
		if err := json.NewEncoder(out).Encode(json.RawMessage(body)); err != nil {
			return err
		}
		cursor = event.Sequence
		terminal = kind == "completed" || kind == "cancelled" || kind == "failed"
		id, kind, body = "", "", ""
	}
	if lines.Err() != nil || body != "" || kind != "" || id != "" {
		return invalid
	}
	// A stream with an advanced cursor can already have reached its terminal record.
	if !terminal && cursor == 0 {
		return invalid
	}
	return nil
}
