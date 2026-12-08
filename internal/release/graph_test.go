package release_test

import (
	"encoding/json"
	"os"
	"testing"
)

func TestReleaseGraph(t *testing.T) {
	raw, err := os.ReadFile("../../release/v0.5.json")
	if err != nil {
		t.Fatal(err)
	}
	var graph struct {
		Release string `json:"release"`
		Tracker int    `json:"tracker"`
		Issues  []struct {
			Issue     int    `json:"issue"`
			Parent    int    `json:"parent"`
			Title     string `json:"title"`
			DependsOn []int  `json:"dependsOn"`
			Blocking  bool   `json:"releaseBlocking"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	if graph.Release != "v0.5" || graph.Tracker != 2 || len(graph.Issues) == 0 {
		t.Fatal("invalid release graph")
	}
	deps := map[int][]int{}
	for _, i := range graph.Issues {
		if i.Issue <= 0 || i.Parent <= 0 || i.Title == "" || !i.Blocking {
			t.Fatalf("invalid issue: %+v", i)
		}
		if _, exists := deps[i.Issue]; exists {
			t.Fatalf("duplicate issue: %d", i.Issue)
		}
		deps[i.Issue] = i.DependsOn
	}
	state := map[int]uint8{}
	var visit func(int)
	visit = func(n int) {
		if state[n] == 1 {
			t.Fatalf("cycle at issue %d", n)
		}
		if state[n] == 2 {
			return
		}
		d, ok := deps[n]
		if !ok {
			t.Fatalf("unknown issue %d", n)
		}
		state[n] = 1
		for _, child := range d {
			visit(child)
		}
		state[n] = 2
	}
	for n := range deps {
		visit(n)
	}
	if len(deps[64]) != len(deps)-1 {
		t.Fatal("release acceptance must depend on every implementation issue")
	}
}
