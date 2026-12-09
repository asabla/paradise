//go:build integration

package runtime_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	telemetry "github.com/asabla/paradise/api/telemetry/v1"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type suite struct {
	t      *testing.T
	url    string
	tokens map[string]string
}
type status struct {
	ID, Session, State, Approval string
	Result                       map[string]any
}
type event struct {
	Sequence int
	Type     string
	Data     json.RawMessage
}

func (s suite) request(user, method, path string, body any, code int) *http.Response {
	s.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		s.t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(s.t.Context(), method, s.url+path, bytes.NewReader(b))
	if err != nil {
		s.t.Fatal(err)
	}
	if token := s.tokens[user]; token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	if r.StatusCode != code {
		r.Body.Close()
		s.t.Fatalf("%s %s as %s returned %d, want %d", method, path, user, r.StatusCode, code)
	}
	return r
}
func (s suite) call(user, method, path string, body any, code int, dst any) {
	s.t.Helper()
	res := s.request(user, method, path, body, code)
	defer res.Body.Close()
	if dst != nil {
		if err := json.NewDecoder(res.Body).Decode(dst); err != nil {
			s.t.Fatal(err)
		}
	}
}
func (s suite) stream(path string, after, n int) []event {
	s.t.Helper()
	res := s.request("bob", "GET", fmt.Sprintf("%s/events?after=%d", path, after), nil, 200)
	defer res.Body.Close()
	if res.Header.Get("Content-Type") != "text/event-stream" {
		s.t.Fatal("stream content type")
	}
	var out []event
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var ev event
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err != nil {
			s.t.Fatal(err)
		}
		if ev.Sequence != after+len(out)+1 {
			s.t.Fatalf("unexpected sequence %d", ev.Sequence)
		}
		out = append(out, ev)
		if n > 0 && len(out) == n {
			return out
		}
	}
	if err := sc.Err(); err != nil {
		s.t.Fatal(err)
	}
	if n > len(out) {
		s.t.Fatalf("stream closed after %d events", len(out))
	}
	return out
}
func names(events []event) []string {
	var out []string
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}
func TestRuntime(t *testing.T) {
	dir := os.Getenv("PARADISE_PROJECT_TEST_DIR")
	s := suite{t, os.Getenv("PARADISE_RUNTIME_TEST_URL"), map[string]string{}}
	for _, user := range []string{"alice", "bob", "worker"} {
		b, err := os.ReadFile(filepath.Join(dir, user+".token"))
		if err != nil {
			t.Fatal(err)
		}
		s.tokens[user] = string(b)
	}
	raw, err := os.ReadFile("../../api/runtime/v1/testdata/invocation.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		First, Next, Job, Service       map[string]any
		ApprovedEvents, CancelledEvents []string
		NextResult                      map[string]any
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	const runs = "/runtime/v1/projects/alpha/runs"
	var first status
	s.call("bob", "POST", runs, fixture.First, 202, &first)
	path := runs + "/" + first.ID
	var observed status
	initial := s.stream(path, 0, 2)
	s.call("bob", "GET", path, nil, 200, &observed)
	if observed.State != "paused" || observed.Approval == "" || observed.Session == "" {
		t.Fatal("missing pending approval or session")
	}
	s.call("bob", "GET", path+"/observation", nil, 409, nil)
	s.call("worker", "GET", path+"/observation", nil, 404, nil)
	approval := path + "/approvals/" + observed.Approval
	s.call("", "GET", path, nil, 401, nil)
	s.call("worker", "GET", path, nil, 404, nil)
	s.call("worker", "GET", path+"/events", nil, 404, nil)
	s.call("alice", "GET", "/runtime/v1/projects/beta/runs/"+first.ID, nil, 404, nil)
	s.call("alice", "POST", runs, fixture.Service, 403, nil)
	allow := map[string]bool{"allow": true}
	s.call("worker", "POST", approval, allow, 403, nil)
	s.call("bob", "POST", approval, allow, 403, nil)
	fixture.Next["session"] = first.Session
	s.call("worker", "POST", runs, fixture.Next, 404, nil)
	s.call("bob", "POST", runs, fixture.Next, 409, nil)
	s.call("alice", "POST", approval, allow, 204, nil)
	s.call("alice", "POST", approval, allow, 409, nil)
	rest := s.stream(path, 2, 0)
	if got := names(append(initial, rest...)); !reflect.DeepEqual(got, fixture.ApprovedEvents) {
		t.Fatalf("events %v", got)
	}
	var failure map[string]string
	s.call("bob", "GET", path+"/events?after=0", nil, 410, &failure)
	if failure["code"] != "cursor_expired" {
		t.Fatal("missing cursor_expired")
	}
	s.call("bob", "GET", path+"/events?after=200", nil, 400, nil)
	s.call("bob", "GET", path, nil, 200, &observed)
	if observed.State != "completed" || observed.Result["value"] != "first" {
		t.Fatal("unexpected session output")
	}
	var next status
	s.call("bob", "POST", runs, fixture.Next, 202, &next)
	s.stream(runs+"/"+next.ID, 0, 0)
	s.call("bob", "GET", runs+"/"+next.ID, nil, 200, &observed)
	if os.Getenv("PARADISE_RUNTIME_TEST_FRAMEWORK") == "langgraph" {
		fixture.NextResult["graph"] = map[string]any{
			"version": float64(1), "turns": float64(2), "result": fixture.NextResult["value"],
		}
	}
	if !reflect.DeepEqual(observed.Result, fixture.NextResult) {
		t.Fatal("session history lost")
	}
	var job status
	s.call("bob", "POST", runs, fixture.Job, 202, &job)
	jobPath := runs + "/" + job.ID
	held := s.stream(jobPath, 0, 2)
	s.call("bob", "POST", jobPath+"/cancel", nil, 403, nil)
	s.call("worker", "POST", jobPath+"/cancel", nil, 204, nil)
	s.call("worker", "POST", jobPath+"/cancel", nil, 204, nil)
	if got := names(append(held, s.stream(jobPath, 2, 0)...)); !reflect.DeepEqual(got, fixture.CancelledEvents) {
		t.Fatalf("events %v", got)
	}
	var svc status
	s.call("bob", "POST", runs, fixture.Service, 202, &svc)
	s.stream(runs+"/"+svc.ID, 0, 0)
	s.call("bob", "GET", runs+"/"+svc.ID, nil, 200, &observed)
	if observed.State != "completed" || observed.Result["value"] != "hello" {
		t.Fatal("service output")
	}
	var rejected status
	s.call("bob", "POST", runs, fixture.Job, 202, &rejected)
	failedPath := runs + "/" + rejected.ID
	s.stream(failedPath, 0, 2)
	s.call("bob", "GET", failedPath, nil, 200, &rejected)
	if rejected.Approval == "" {
		t.Fatal("missing approval for rejected run")
	}
	s.call("alice", "POST", failedPath+"/approvals/"+rejected.Approval, map[string]bool{"allow": false}, 204, nil)
	remainder := s.stream(failedPath, 2, 0)
	if len(remainder) == 0 || remainder[len(remainder)-1].Type != "failed" {
		t.Fatal("rejected run did not emit its terminal failure")
	}
	for _, tc := range []struct{ path, outcome string }{{path, "succeeded"}, {jobPath, "cancelled"}, {failedPath, "failed"}} {
		var o telemetry.Observation
		s.call("bob", "GET", tc.path+"/observation", nil, 200, &o)
		start, e1 := strconv.ParseInt(o.Start, 10, 64)
		end, e2 := strconv.ParseInt(o.End, 10, 64)
		if e1 != nil || e2 != nil || start <= 0 || end < start || o.Operation != "invoke_agent" || o.Outcome != tc.outcome || o.Claims["paradise.project.name"] != "alpha" || o.Claims["paradise.run.id"] != strings.TrimPrefix(tc.path, runs+"/") {
			t.Fatal("incorrect authoritative operation interval")
		}
	}
	// A new connection at the terminal cursor ends immediately with no more data.
	res := s.request("bob", "GET", runs+"/"+svc.ID+"/events?after=3", nil, 200)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || len(b) != 0 {
		t.Fatal("terminal replay duplicated events")
	}
}
