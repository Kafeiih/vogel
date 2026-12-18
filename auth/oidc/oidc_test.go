package oidc_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/kafeiih/vogel/auth"
	"github.com/kafeiih/vogel/auth/oidc"
)

var _ auth.Authenticator = (*oidc.Authenticator)(nil)

func newAuthenticator(t *testing.T, iss *testIssuer, mutate ...func(*oidc.Config)) *oidc.Authenticator {
	t.Helper()
	cfg := oidc.Config{Issuer: iss.URL(), Audience: testAudience}
	for _, m := range mutate {
		m(&cfg)
	}
	a, err := oidc.New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a
}

func TestAuthenticate_ValidToken(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)

	p, err := a.Authenticate(context.Background(), iss.sign(iss.claims()))
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if p.UserID != "user-1" || p.Username != "alice" {
		t.Errorf("principal = %+v, want user-1/alice", p)
	}
	if len(p.Roles) != 0 {
		t.Errorf("Roles = %v, want none without a RolesClaim", p.Roles)
	}
}

func TestAuthenticate_AudienceAsString(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	c := iss.claims()
	c["aud"] = testAudience
	if _, err := a.Authenticate(context.Background(), iss.sign(c)); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
}

func TestAuthenticate_Username(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)

	tests := []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{"preferred_username wins", func(c map[string]any) { c["email"] = "a@example.com" }, "alice"},
		{"email fallback", func(c map[string]any) { delete(c, "preferred_username"); c["email"] = "a@example.com" }, "a@example.com"},
		{"none", func(c map[string]any) { delete(c, "preferred_username") }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := iss.claims()
			tt.mutate(c)
			p, err := a.Authenticate(context.Background(), iss.sign(c))
			if err != nil {
				t.Fatal(err)
			}
			if p.Username != tt.want {
				t.Errorf("Username = %q, want %q", p.Username, tt.want)
			}
		})
	}
}

func TestAuthenticate_Roles(t *testing.T) {
	iss := newTestIssuer(t)
	tests := []struct {
		name  string
		claim string
		set   func(map[string]any)
		want  []string
	}{
		{"flat array", "roles", func(c map[string]any) { c["roles"] = []string{"admin", "viewer"} }, []string{"admin", "viewer"}},
		{"nested path", "realm_access.roles", func(c map[string]any) {
			c["realm_access"] = map[string]any{"roles": []string{"editor"}}
		}, []string{"editor"}},
		{"literal key with dots", "https://example.com/roles", func(c map[string]any) {
			c["https://example.com/roles"] = []string{"owner"}
		}, []string{"owner"}},
		{"space separated string", "roles", func(c map[string]any) { c["roles"] = "a b" }, []string{"a", "b"}},
		{"missing claim", "roles", func(map[string]any) {}, nil},
		{"missing nested parent", "realm_access.roles", func(map[string]any) {}, nil},
		{"wrong type is ignored", "roles", func(c map[string]any) { c["roles"] = 42 }, nil},
		{"non-string items are skipped", "roles", func(c map[string]any) { c["roles"] = []any{"a", 1, "b", nil} }, []string{"a", "b"}},
		{"claim ignored when not configured", "", func(c map[string]any) { c["roles"] = []string{"admin"} }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAuthenticator(t, iss, func(c *oidc.Config) { c.RolesClaim = tt.claim })
			c := iss.claims()
			tt.set(c)
			p, err := a.Authenticate(context.Background(), iss.sign(c))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(p.Roles, tt.want) {
				t.Errorf("Roles = %v, want %v", p.Roles, tt.want)
			}
		})
	}
}

func TestAuthenticate_RejectsInvalidTokens(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	now := time.Now()

	tests := []struct {
		name  string
		token func() string
	}{
		{"wrong audience", func() string { c := iss.claims(); c["aud"] = []string{"other"}; return iss.sign(c) }},
		{"missing audience", func() string { c := iss.claims(); delete(c, "aud"); return iss.sign(c) }},
		{"wrong issuer", func() string { c := iss.claims(); c["iss"] = "https://evil.example.com"; return iss.sign(c) }},
		{"missing issuer", func() string { c := iss.claims(); delete(c, "iss"); return iss.sign(c) }},
		{"expired", func() string { c := iss.claims(); c["exp"] = now.Add(-time.Hour).Unix(); return iss.sign(c) }},
		{"missing exp", func() string { c := iss.claims(); delete(c, "exp"); return iss.sign(c) }},
		{"not yet valid", func() string { c := iss.claims(); c["nbf"] = now.Add(time.Hour).Unix(); return iss.sign(c) }},
		{"issued in the future", func() string { c := iss.claims(); c["iat"] = now.Add(time.Hour).Unix(); return iss.sign(c) }},
		{"missing subject", func() string { c := iss.claims(); delete(c, "sub"); return iss.sign(c) }},
		{"empty subject", func() string { c := iss.claims(); c["sub"] = ""; return iss.sign(c) }},
		{"bad signature", func() string { return iss.signUnknownKey(iss.claims()) }},
		{"tampered payload", func() string {
			parts := strings.Split(iss.sign(iss.claims()), ".")
			other := strings.Split(iss.sign(func() map[string]any { c := iss.claims(); c["sub"] = "admin"; return c }()), ".")
			return parts[0] + "." + other[1] + "." + parts[2]
		}},
		{"alg none", func() string { return unsignedNone(iss.claims()) }},
		{"alg HS256 keyed with the public key", func() string { return iss.hs256WithPublicKey(iss.claims()) }},
		{"empty token", func() string { return "" }},
		{"garbage", func() string { return "not-a-jwt" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := a.Authenticate(context.Background(), tt.token())
			if err == nil {
				t.Fatalf("Authenticate accepted the token, principal %+v", p)
			}
			if !errors.Is(err, auth.ErrUnauthenticated) {
				t.Errorf("err = %v, want it to wrap auth.ErrUnauthenticated", err)
			}
			if errors.Is(err, auth.ErrServiceUnavailable) {
				t.Errorf("err = %v, must not be reported as an outage", err)
			}
		})
	}
}

func TestAuthenticate_Leeway(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	now := time.Now()

	c := iss.claims()
	c["nbf"] = now.Add(20 * time.Second).Unix()
	c["iat"] = now.Add(20 * time.Second).Unix()
	if _, err := a.Authenticate(context.Background(), iss.sign(c)); err != nil {
		t.Errorf("nbf/iat 20s ahead should be tolerated: %v", err)
	}

	c = iss.claims()
	c["exp"] = now.Add(-10 * time.Second).Unix()
	if _, err := a.Authenticate(context.Background(), iss.sign(c)); err != nil {
		t.Errorf("exp 10s ago should be tolerated: %v", err)
	}
}

func TestAuthenticate_ES256(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	if _, err := a.Authenticate(context.Background(), iss.signES256(iss.claims())); err != nil {
		t.Fatalf("ES256 token with a key published in the JWKS: %v", err)
	}
}

func TestAuthenticate_KeyRotation(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatal(err)
	}
	hits := iss.jwksHits.Load()
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatal(err)
	}
	if got := iss.jwksHits.Load(); got != hits {
		t.Errorf("JWKS fetched %d times for a cached key, want %d", got, hits)
	}

	// The issuer rotates: a new key id appears, the old one disappears.
	newKey := newTestIssuer(t)
	iss.key, iss.kid = newKey.key, "key-2"
	iss.keys.Store(&jose.JSONWebKeySet{Keys: []jose.JSONWebKey{iss.publicJWK(iss.key.Public(), "key-2")}})
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatalf("token signed by the rotated key: %v", err)
	}
}

func TestAuthenticate_JWKSOutageIsServiceUnavailable(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusInternalServerError} {
		iss := newTestIssuer(t)
		a := newAuthenticator(t, iss)
		iss.jwksStatus.Store(int32(status))

		// An unknown kid forces a JWKS refresh, which now fails.
		tok := iss.signWith("RS256", iss.key, "unknown-kid", iss.claims())
		_, err := a.Authenticate(context.Background(), tok)
		if !errors.Is(err, auth.ErrServiceUnavailable) {
			t.Errorf("status %d: err = %v, want auth.ErrServiceUnavailable", status, err)
		}
	}
}

func TestAuthenticate_CachedKeysSurviveOutage(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatal(err)
	}
	iss.srv.Close()
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatalf("a cached key must keep working while the issuer is down: %v", err)
	}
}
