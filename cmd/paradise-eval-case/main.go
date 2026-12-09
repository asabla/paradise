// Command paradise-eval-case observes one indexed case inside an isolated Job.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	evaluation "github.com/asabla/paradise/api/evaluation/v1"
	runtimev1 "github.com/asabla/paradise/api/runtime/v1"
	"github.com/google/uuid"
)

const origin = "http://127.0.0.1:8081"
const realm = "http://127.0.0.1:8080/realms/paradise-eval"

var client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func request(ctx context.Context, method, path, token, content string, body io.Reader, status int) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if content != "" {
		req.Header.Set("Content-Type", content)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("local evaluation service unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != status {
		return nil, errors.New("local evaluation service refused request")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(data) > 65536 {
		return nil, errors.New("oversized evaluation response")
	}
	return data, nil
}
func token(ctx context.Context) (string, error) {
	pass, err := os.ReadFile("/run/eval-auth/password")
	if err != nil {
		return "", err
	}
	form := url.Values{"client_id": {"paradise-eval"}, "grant_type": {"password"}, "username": {"fixture"}, "password": {string(pass)}}
	b, err := request(ctx, "POST", realm+"/protocol/openid-connect/token", "", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()), 200)
	var v struct {
		Token string `json:"access_token"`
	}
	if err != nil || json.Unmarshal(b, &v) != nil || v.Token == "" {
		return "", errors.New("evaluation identity unavailable")
	}
	return v.Token, nil
}
func invoke(ctx context.Context, access string, input evaluation.ExecutionInput) (json.RawMessage, string) {
	raw, err := request(ctx, "GET", origin+runtimev1.DiscoveryPath, "", "", nil, 200)
	if err != nil {
		return nil, "evaluator_error"
	}
	cap, err := runtimev1.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "candidate_error"
	}
	job := false
	for _, profile := range cap.Profiles {
		if profile.Name == "job" {
			job = true
		}
	}
	if !job {
		return nil, "candidate_error"
	}
	const runs = origin + "/runtime/v1/projects/offline/runs"
	payload, _ := json.Marshal(struct {
		Profile string          `json:"profile"`
		Input   json.RawMessage `json:"input"`
	}{"job", input.Input})
	b, err := request(ctx, "POST", runs, access, "application/json", bytes.NewReader(payload), 202)
	type runStatus struct {
		ID, State string
		Result    json.RawMessage
	}
	var status runStatus
	if err != nil || json.Unmarshal(b, &status) != nil {
		return nil, "candidate_error"
	}
	id, err := uuid.Parse(status.ID)
	if err != nil || id == uuid.Nil || id.String() != status.ID {
		return nil, "candidate_error"
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		b, err = request(ctx, "GET", runs+"/"+id.String(), access, "", nil, 200)
		status = runStatus{}
		if err != nil || json.Unmarshal(b, &status) != nil || status.ID != id.String() {
			return nil, "candidate_error"
		}
		switch status.State {
		case "completed":
			result := status.Result
			if input.ResultField != "" {
				var fields map[string]json.RawMessage
				if json.Unmarshal(result, &fields) != nil {
					return nil, "candidate_error"
				}
				result = fields[input.ResultField]
			}
			if !json.Valid(result) {
				return nil, "candidate_error"
			}
			return result, ""
		case "running":
		default:
			return nil, "candidate_error"
		}
		select {
		case <-ctx.Done():
			return nil, "candidate_error"
		case <-ticker.C:
		}
	}
}
func run() error {
	expected := flag.String("bundle-digest", "", "expected exact bundle SHA-256")
	image := flag.String("candidate", "", "expected candidate digest reference")
	deadline := flag.Duration("timeout", 30*time.Second, "per-case invocation timeout")
	flag.Parse()
	index, err := strconv.Atoi(os.Getenv("JOB_COMPLETION_INDEX"))
	if err != nil || *deadline <= 0 {
		return errors.New("invalid case index or timeout")
	}
	f, err := os.Open("/run/eval-bundle/bundle.json")
	if err != nil {
		return err
	}
	defer f.Close()
	receipt, inputs, err := evaluation.ExecutionInputs(f)
	if err != nil || receipt.BundleDigest != *expected || receipt.Candidate != *image || index < 0 || index >= len(inputs) {
		return errors.New("bundle does not match scheduled case")
	}
	input := inputs[index]
	ctx, cancel := context.WithTimeout(context.Background(), *deadline)
	defer cancel()
	access, err := token(ctx)
	if err != nil {
		return err
	}
	output, failure := invoke(ctx, access, input)
	obs := evaluation.Observation{Case: input.ID, Output: output, Failure: failure}
	record, err := json.Marshal(obs)
	if err != nil {
		return err
	}
	// Kubernetes shares its termination-message budget across all Pod containers.
	// Keep the entire receipt below a single 4 KiB slot.
	if len(record) > 3072 {
		obs.Output = nil
		obs.Failure = "evaluator_error"
		record, err = json.Marshal(obs)
	}
	if err != nil || len(record) > 3072 {
		return errors.New("case identity exceeds receipt capacity")
	}
	return os.WriteFile("/dev/termination-log", record, 0600)
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
