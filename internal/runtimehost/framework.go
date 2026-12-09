package runtimehost

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"time"

	strict "sigs.k8s.io/json"
)

// FrameworkExecutor connects to an operator-configured Unix socket on a shared
// Pod volume. Each invocation gets its own connection and a bounded lifetime.
func FrameworkExecutor(socket string, lifetime time.Duration) (Executor, error) {
	if !filepath.IsAbs(socket) || lifetime <= 0 {
		return nil, errors.New("absolute framework socket and positive invocation lifetime required")
	}
	return func(parent context.Context, input, previous json.RawMessage, control *Control) (json.RawMessage, error) {
		ctx, cancel := context.WithTimeout(parent, lifetime)
		defer cancel()
		var dialer net.Dialer
		conn, err := dialer.DialContext(ctx, "unix", socket)
		if err != nil {
			return nil, err
		}
		defer conn.Close()
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stop()
		writer := json.NewEncoder(conn)
		request := struct {
			Version  string          `json:"version"`
			Input    json.RawMessage `json:"input"`
			Previous json.RawMessage `json:"previous,omitempty"`
		}{"paradise.framework/v1", input, previous}
		if err := writer.Encode(request); err != nil {
			return nil, err
		}
		scan := bufio.NewScanner(conn)
		scan.Buffer(make([]byte, 4096), 64<<10)
		total := 0
		for i := 0; i < 1024 && scan.Scan(); i++ {
			frame := scan.Bytes()
			total += len(frame)
			var msg struct {
				Type string          `json:"type"`
				Data json.RawMessage `json:"data,omitempty"`
			}
			problems, err := strict.UnmarshalStrict(frame, &msg)
			if total > 2<<20 || err != nil || len(problems) > 0 {
				return nil, errors.New("invalid framework message")
			}
			switch msg.Type {
			case "output":
				if err := control.Emit(msg.Data); err != nil {
					return nil, err
				}
			case "approval":
				if len(msg.Data) != 0 {
					return nil, errors.New("unexpected approval data")
				}
				allow, err := control.AwaitApproval(ctx)
				if err != nil {
					return nil, err
				}
				if err = writer.Encode(struct {
					Allow bool `json:"allow"`
				}{allow}); err != nil {
					return nil, err
				}
				if !allow {
					return nil, errors.New("approval denied")
				}
			case "result":
				if len(msg.Data) == 0 {
					return nil, errors.New("framework result missing")
				}
				return msg.Data, nil
			default:
				return nil, errors.New("framework failed or sent unsupported message")
			}
		}
		return nil, errors.New("framework ended without a valid result")
	}, nil
}
