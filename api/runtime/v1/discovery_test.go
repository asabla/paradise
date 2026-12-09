package v1

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestDiscoveryFixtures(t *testing.T) {
	raw, err := os.ReadFile("testdata/discovery.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Case     string
		Valid    bool
		Document json.RawMessage
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			_, err := Decode(bytes.NewReader(tc.Document))
			if (err == nil) != tc.Valid {
				t.Fatalf("expected valid=%t, error=%v", tc.Valid, err)
			}
		})
	}
}
func TestMalformedAdvertisement(t *testing.T) {
	for _, s := range []string{`{"protocolVersion":"paradise.runtime/v1","profiles":[],"profiles":[]}`, strings.Repeat("x", 65537)} {
		if _, err := Decode(strings.NewReader(s)); err == nil {
			t.Fatal("accepted invalid discovery document")
		}
	}
}
