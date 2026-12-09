// Package identity authenticates bearer access tokens from a configured Keycloak realm.
package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// Principal identifies the caller across issuers. It carries no authorization grants.
type Principal struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}

type Verifier struct {
	tokens *oidc.IDTokenVerifier
}

func validEndpoint(raw string, allowLoopback bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return allowLoopback && u.Scheme == "http" && (u.Hostname() == "localhost" || ip.IsLoopback())
}

// Discover loads the configured issuer's metadata. HTTP is available only for
// loopback development issuers and their loopback signing-key endpoint.
func Discover(ctx context.Context, issuer, audience string) (*Verifier, error) {
	if !validEndpoint(issuer, true) || strings.TrimSpace(audience) == "" {
		return nil, errors.New("configure an OIDC issuer and a nonempty API audience")
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	ctx = oidc.ClientContext(ctx, client)
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, err
	}
	var metadata struct {
		Keys string `json:"jwks_uri"`
	}
	if err := provider.Claims(&metadata); err != nil || !validEndpoint(metadata.Keys, strings.HasPrefix(issuer, "http://")) {
		return nil, errors.New("invalid OIDC signing-key endpoint")
	}
	return &Verifier{tokens: provider.VerifierContext(ctx, &oidc.Config{
		ClientID:             audience,
		SupportedSigningAlgs: []string{oidc.RS256},
	})}, nil
}

type verifiedCaller struct {
	principal Principal
	expires   time.Time
}

func (v *Verifier) authenticate(r *http.Request) (verifiedCaller, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return verifiedCaller{}, false
	}
	scheme, raw, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || raw == "" {
		return verifiedCaller{}, false
	}
	return v.verify(r.Context(), raw)
}

// BearerContext verifies an explicitly supplied access token for a trusted dispatcher.
func (v *Verifier) BearerContext(ctx context.Context, raw string) (context.Context, error) {
	p, ok := v.verify(ctx, raw)
	if !ok {
		return nil, errors.New("valid bearer access token required")
	}
	return context.WithValue(ctx, principalKey{}, p), nil
}

func (v *Verifier) verify(ctx context.Context, raw string) (verifiedCaller, bool) {
	token, err := v.tokens.Verify(ctx, raw)
	if err != nil || token.Subject == "" {
		return verifiedCaller{}, false
	}
	var claims struct {
		Type string `json:"typ"`
	}
	if err := token.Claims(&claims); err != nil || claims.Type != "Bearer" {
		return verifiedCaller{}, false
	}
	return verifiedCaller{Principal{Issuer: token.Issuer, Subject: token.Subject}, token.Expiry}, true
}

type principalKey struct{}

// Caller returns the principal verified by Authenticated for this request.
func Caller(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(verifiedCaller)
	return p.principal, ok
}

// ValidUntil bounds streaming responses to the lifetime of the verified token.
func ValidUntil(ctx context.Context) time.Time {
	p, _ := ctx.Value(principalKey{}).(verifiedCaller)
	return p.expires
}

func (v *Verifier) Authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		p, ok := v.authenticate(r)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="paradise"`)
			http.Error(w, "valid bearer access token required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}

// Handler exposes the verified caller's identity.
func (v *Verifier) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/identity", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Caller(r.Context())
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(p)
	})
	return v.Authenticated(mux)
}
