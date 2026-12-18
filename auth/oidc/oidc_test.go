package oidc_test

import (
	"context"
	"errors"
	"fmt"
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
	clock := newFakeClock(a)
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

	// Inside the refresh interval the new key is not fetched yet...
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("rotated key inside the refresh interval: err = %v, want auth.ErrUnauthenticated", err)
	}
	// ...and it is once the interval has passed.
	clock.advance(oidc.DefaultJWKSRefreshMinInterval + time.Second)
	// go-oidc wakes the waiters of a JWKS download before it frees its
	// in-flight slot, so a call made right after the throttled one can still
	// join that finished download and get its error. Retry briefly until a
	// fresh download runs.
	var err error
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err = a.Authenticate(context.Background(), iss.sign(iss.claims())); err == nil {
			return
		}
	}
	t.Fatalf("token signed by the rotated key: %v", err)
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

type fakeClock struct{ t time.Time }

func newFakeClock(a *oidc.Authenticator) *fakeClock {
	c := &fakeClock{t: time.Now()}
	oidc.SetRefreshClock(a, func() time.Time { return c.t })
	return c
}

func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func TestAuthenticate_UnknownKidFloodDoesNotHammerTheIssuer(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	newFakeClock(a)
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatal(err)
	}
	before := iss.jwksHits.Load()

	for i := 0; i < 100; i++ {
		kid := fmt.Sprintf("random-%d", i)
		_, err := a.Authenticate(context.Background(), iss.signWith("RS256", iss.key, kid, iss.claims()))
		if !errors.Is(err, auth.ErrUnauthenticated) || errors.Is(err, auth.ErrServiceUnavailable) {
			t.Fatalf("token %d: err = %v, want auth.ErrUnauthenticated only", i, err)
		}
	}
	if extra := iss.jwksHits.Load() - before; extra > 1 {
		t.Errorf("100 unknown-kid tokens caused %d JWKS fetches, want at most 1", extra)
	}
}

func TestAuthenticate_BadSignatureWithKnownKidIsThrottledToo(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	newFakeClock(a)
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatal(err)
	}
	before := iss.jwksHits.Load()
	for i := 0; i < 20; i++ {
		_, _ = a.Authenticate(context.Background(), iss.signUnknownKey(iss.claims()))
	}
	if extra := iss.jwksHits.Load() - before; extra > 1 {
		t.Errorf("20 forged tokens caused %d JWKS fetches, want at most 1", extra)
	}
}

func TestAuthenticate_RefreshIntervalIsConfigurable(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss, func(c *oidc.Config) { c.JWKSRefreshMinInterval = time.Minute })
	clock := newFakeClock(a)
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatal(err)
	}
	hits := iss.jwksHits.Load()
	clock.advance(45 * time.Second)
	_, _ = a.Authenticate(context.Background(), iss.signWith("RS256", iss.key, "other", iss.claims()))
	if iss.jwksHits.Load() != hits {
		t.Fatal("refetched before the configured interval")
	}
	clock.advance(30 * time.Second)
	// As in TestAuthenticate_KeyRotation, a call made right after the
	// throttled one can join go-oidc's finished download and never reach the
	// gate. Retry briefly until a fresh download runs; the gate still lets
	// only one through, so the count below must be exactly one more.
	for deadline := time.Now().Add(2 * time.Second); iss.jwksHits.Load() == hits && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		_, _ = a.Authenticate(context.Background(), iss.signWith("RS256", iss.key, "other", iss.claims()))
	}
	if iss.jwksHits.Load() != hits+1 {
		t.Fatalf("JWKS fetches = %d, want %d after the interval", iss.jwksHits.Load(), hits+1)
	}
}

func TestAuthenticate_OversizedJWKSIsServiceUnavailable(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	iss.jwksHuge.Store(true)
	_, err := a.Authenticate(context.Background(), iss.sign(iss.claims()))
	if !errors.Is(err, auth.ErrServiceUnavailable) {
		t.Fatalf("err = %v, want auth.ErrServiceUnavailable", err)
	}
}

func TestNew_OversizedDiscoveryIsRejected(t *testing.T) {
	iss := newTestIssuer(t)
	iss.discoveryHuge.Store(true)
	_, err := oidc.New(context.Background(), oidc.Config{Issuer: iss.URL(), Audience: "a"})
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want a too-large error", err)
	}
}

func TestAuthenticate_JWKSRedirectIsRefused(t *testing.T) {
	iss := newTestIssuer(t)
	a := newAuthenticator(t, iss)
	iss.jwksRedirect.Store(true)
	_, err := a.Authenticate(context.Background(), iss.sign(iss.claims()))
	if !errors.Is(err, auth.ErrServiceUnavailable) {
		t.Fatalf("err = %v, want auth.ErrServiceUnavailable", err)
	}
	if iss.jwksRealHits.Load() != 0 {
		t.Error("the redirect was followed")
	}
}

func TestNew_NegativeRefreshIntervalIsRejected(t *testing.T) {
	iss := newTestIssuer(t)
	_, err := oidc.New(context.Background(), oidc.Config{Issuer: iss.URL(), Audience: "a", JWKSRefreshMinInterval: -time.Second})
	if err == nil || !strings.Contains(err.Error(), "refresh interval must not be negative") {
		t.Fatalf("err = %v", err)
	}
}
