package design_test

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	if len(hex) != 7 || hex[0] != '#' {
		t.Fatalf("invalid color %q", hex)
	}
	var channels [3]float64
	for i := range channels {
		n, err := strconv.ParseUint(hex[1+i*2:3+i*2], 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		c := float64(n) / 255
		if c <= 0.04045 {
			channels[i] = c / 12.92
		} else {
			channels[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*channels[0] + 0.7152*channels[1] + 0.0722*channels[2]
}

func TestSemanticColorContrast(t *testing.T) {
	raw, err := os.ReadFile("../../design/tokens.json")
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile("../../design/tokens.css")
	if err != nil {
		t.Fatal(err)
	}
	var tokens struct {
		Color map[string]map[string]string `json:"color"`
	}
	if err := json.Unmarshal(raw, &tokens); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		p := tokens.Color[theme]
		if p == nil {
			t.Fatalf("missing theme %s", theme)
		}
		check := func(fg, bg string, minimum float64) {
			a, b := luminance(t, p[fg]), luminance(t, p[bg])
			ratio := (math.Max(a, b) + 0.05) / (math.Min(a, b) + 0.05)
			if ratio < minimum {
				t.Errorf("%s %s/%s contrast %.2f < %.1f", theme, fg, bg, ratio, minimum)
			}
		}
		for _, bg := range []string{"canvas", "surface", "surfaceMuted"} {
			for _, fg := range []string{"text", "textMuted", "positive", "warning", "danger", "info"} {
				check(fg, bg, 4.5)
			}
			for _, fg := range []string{"focus", "controlBorder"} {
				check(fg, bg, 3)
			}
		}
		check("accentText", "accent", 4.5)
		for _, color := range p {
			if !strings.Contains(string(css), color) {
				t.Errorf("CSS missing token %s", color)
			}
		}
	}
}
