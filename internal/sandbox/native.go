// Package sandbox reconciles immutable project requests against one operator-provisioned OpenShell workspace.
package sandbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const bindingLabel = "paradise-request"

type Native struct {
	Binary, Gateway, Workspace, Image string
	MaxLifetime                       time.Duration
}
type remote struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Workspace string            `json:"workspace"`
	Phase     string            `json:"phase"`
	Labels    map[string]string `json:"labels"`
}
type limited struct{ data bytes.Buffer }

func (b *limited) Write(p []byte) (int, error) {
	if len(p) > 1<<20-b.data.Len() {
		return 0, errors.New("native response exceeds limit")
	}
	return b.data.Write(p)
}

func (n Native) call(ctx context.Context, args ...string) ([]byte, error) {
	call, stop := context.WithTimeout(ctx, 150*time.Second)
	defer stop()
	cmd := exec.CommandContext(call, n.Binary, append([]string{"--gateway", n.Gateway, "--workspace", n.Workspace, "sandbox"}, args...)...)
	// Only the explicitly provisioned CLI profile may supply endpoint, TLS and credentials.
	cmd.Env = []string{}
	for _, key := range []string{"HOME", "PATH", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if v, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+v)
		}
	}
	var out limited
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return nil, errors.New("native workspace operation unavailable")
	}
	return out.data.Bytes(), nil
}

// OpenShell 0.1.12 limits routable names to 19 characters. The complete UID
// remains the ownership label, and a conflicting native name is never adopted.
func name(uid string) string {
	digest := sha256.Sum256([]byte(uid))
	encoded := base32.StdEncoding.EncodeToString(digest[:])
	return "p-" + strings.ToLower(encoded[:17])
}
func (n Native) lookup(ctx context.Context, uid string) (*remote, error) {
	raw, err := n.call(ctx, "list", "--selector", bindingLabel+"="+uid, "--page-size", "2", "-o", "json")
	if err != nil {
		return nil, err
	}
	var page struct {
		Sandboxes []remote `json:"sandboxes"`
		Next      string   `json:"next_page_token"`
	}
	if json.Unmarshal(raw, &page) != nil || page.Sandboxes == nil || page.Next != "" || len(page.Sandboxes) > 1 {
		return nil, errors.New("ambiguous native ownership")
	}
	if len(page.Sandboxes) == 0 {
		return nil, nil
	}
	r := &page.Sandboxes[0]
	if r.Name != name(uid) || r.Workspace != n.Workspace || r.ID == "" || r.Labels[bindingLabel] != uid {
		return nil, errors.New("native workspace identity mismatch")
	}
	return r, nil
}
func (n Native) create(ctx context.Context, uid string) error {
	_, err := n.call(ctx, "create", "--name", name(uid), "--label", bindingLabel+"="+uid, "--no-auto-providers", "--from", n.Image, "--detach", "--timeout", "120", "--", "/bin/sleep", strconv.FormatInt(int64(n.MaxLifetime/time.Second), 10))
	return err
}
