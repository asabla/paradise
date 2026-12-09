package feedback

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJudgeUsesOnlyCategoriesAndValidatesResult(t *testing.T) {
	reply := "REVIEW"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/projects/alpha/model/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("unexpected gateway route or credential")
		}
		var in struct {
			Messages []struct{ Content string }
			Model    string
			Choices  struct{ Choice []string } `json:"structured_outputs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Model != "local" || len(in.Messages) != 2 || in.Messages[1].Content != "Rating: unhelpful. Category: latency. Latency target: met." || len(in.Choices.Choice) != 2 {
			t.Error("unexpected model input")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "local", "choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": reply}}}})
	}))
	defer server.Close()
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	j := Judge{Origin: server.URL, Token: token, Model: "local", Weights: "sha256:" + strings.Repeat("a", 64)}
	if err := j.Configure(); err != nil {
		t.Fatal(err)
	}
	obs := judgment{Rating: "unhelpful", Reason: "latency", Latency: true}
	v, err := j.infer(context.Background(), "alpha", obs)
	if err != nil || v != "review" {
		t.Fatal("valid verdict rejected")
	}
	reply = "unexpected text"
	v, err = j.infer(t.Context(), "alpha", obs)
	if err != nil || v != "unknown" {
		t.Fatal("malformed verdict scored")
	}
}
