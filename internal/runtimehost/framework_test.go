package runtimehost

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFrameworkSocket(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		ok          bool
	}{
		{"result", `{"type":"result","data":{"value":"hello"}}`, true},
		{"eof", "", false}, {"unknown", `{"type":"other"}`, false}, {"unbounded", strings.Repeat("x", 70000), false},
		{"empty", `{"type":"result"}`, false}, {"ambiguous", `{"type":"failed","type":"result","data":1}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "worker.sock")
			listener, err := net.Listen("unix", path)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan string, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					done <- ""
					return
				}
				defer conn.Close()
				line, _ := bufio.NewReader(conn).ReadString('\n')
				_, _ = conn.Write([]byte(tc.reply + "\n"))
				done <- line
			}()
			call, err := FrameworkExecutor(path, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			result, err := call(context.Background(), json.RawMessage(`{"value":"hello"}`), nil, nil)
			if (err == nil) != tc.ok {
				t.Fatalf("result %s, error %v", result, err)
			}
			if got := <-done; got != "{\"version\":\"paradise.framework/v1\",\"input\":{\"value\":\"hello\"}}\n" {
				t.Fatalf("unexpected request %q", got)
			}
		})
	}
}
