package identity

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

func TestVerifiedCaller(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	provider := httptest.NewServer(mux)
	defer provider.Close()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": provider.URL, "jwks_uri": provider.URL + "/keys"})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "RS256", Use: "sig"}}})
	})
	verifier, err := Discover(t.Context(), provider.URL, "paradise-api")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
	if err != nil {
		t.Fatal(err)
	}
	sign := func(issuer, audience, subject, kind string, expiry time.Time) string {
		t.Helper()
		raw, err := jwt.Signed(signer).Claims(jwt.Claims{Issuer: issuer, Audience: jwt.Audience{audience}, Subject: subject, Expiry: jwt.NewNumericDate(expiry)}).Claims(map[string]any{"typ": kind}).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	future := time.Now().Add(time.Hour)
	valid := sign(provider.URL, "paradise-api", "alice", "Bearer", future)
	for _, tc := range []struct {
		name, token string
		want        int
	}{
		{"verified", valid, 200}, {"missing", "", 401},
		{"wrong issuer", sign("https://other.invalid", "paradise-api", "alice", "Bearer", future), 401},
		{"wrong audience", sign(provider.URL, "another-api", "alice", "Bearer", future), 401},
		{"expired", sign(provider.URL, "paradise-api", "alice", "Bearer", time.Now().Add(-time.Hour)), 401},
		{"no subject", sign(provider.URL, "paradise-api", "", "Bearer", future), 401},
		{"identity token", sign(provider.URL, "paradise-api", "alice", "ID", future), 401},
		{"malformed", "invalid-token", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/identity", nil)
			if tc.token != "" {
				request.Header.Set("Authorization", "Bearer "+tc.token)
			}
			response := httptest.NewRecorder()
			verifier.Handler().ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status %d, want %d", response.Code, tc.want)
			}
			if tc.want == 200 {
				var got Principal
				if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil || got != (Principal{provider.URL, "alice"}) {
					t.Fatalf("unexpected principal: %+v, %v", got, err)
				}
			}
		})
	}
}
