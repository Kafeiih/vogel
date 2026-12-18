package oidc_test

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kafeiih/vogel/auth/oidc"
)

func TestNew_RejectsInvalidConfig(t *testing.T) {
	iss := newTestIssuer(t)
	tests := []struct {
		name string
		cfg  oidc.Config
		want string
	}{
		{"missing issuer", oidc.Config{Audience: "a"}, "issuer is required"},
		{"missing audience", oidc.Config{Issuer: iss.URL()}, "audience is required"},
		{"negative timeout", oidc.Config{Issuer: iss.URL(), Audience: "a", HTTPTimeout: -time.Second}, "HTTP timeout must not be negative"},
		{"plain http to a remote host", oidc.Config{Issuer: "http://idp.example.com", Audience: "a"}, "http is only allowed for a loopback host"},
		{"bad scheme", oidc.Config{Issuer: "ftp://idp.example.com", Audience: "a"}, "scheme must be"},
		{"no scheme", oidc.Config{Issuer: "idp.example.com", Audience: "a"}, "scheme must be"},
		{"user info", oidc.Config{Issuer: "https://u:p@idp.example.com", Audience: "a"}, "user info"},
		{"query", oidc.Config{Issuer: "https://idp.example.com?x=1", Audience: "a"}, "query or fragment"},
		{"fragment", oidc.Config{Issuer: "https://idp.example.com#x", Audience: "a"}, "query or fragment"},
		{"empty roles claim segment", oidc.Config{Issuer: iss.URL(), Audience: "a", RolesClaim: "realm_access."}, "roles claim"},
		{"leading dot roles claim", oidc.Config{Issuer: iss.URL(), Audience: "a", RolesClaim: ".roles"}, "roles claim"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := oidc.New(context.Background(), tt.cfg)
			if err == nil {
				t.Fatalf("New succeeded: %+v", a)
			}
			if !strings.Contains(err.Error(), tt.want) || !strings.HasPrefix(err.Error(), "auth/oidc: ") {
				t.Errorf("err = %q, want prefix %q and mention %q", err, "auth/oidc: ", tt.want)
			}
		})
	}
}

func TestNew_DiscoveryFailure(t *testing.T) {
	iss := newTestIssuer(t)
	url := iss.URL()
	iss.srv.Close()
	_, err := oidc.New(context.Background(), oidc.Config{Issuer: url, Audience: "a"})
	if err == nil || !strings.Contains(err.Error(), "auth/oidc: ") {
		t.Fatalf("err = %v, want a discovery error", err)
	}
}

func TestNew_IssuerMismatchInDiscovery(t *testing.T) {
	iss := newTestIssuer(t)
	// Trailing slash differs from the "issuer" the discovery document returns.
	_, err := oidc.New(context.Background(), oidc.Config{Issuer: iss.URL() + "/", Audience: "a"})
	if err == nil {
		t.Fatal("New accepted an issuer the discovery document does not echo")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNew_WrapTransportSeesEveryIssuerCall(t *testing.T) {
	iss := newTestIssuer(t)
	var calls atomic.Int32
	a := newAuthenticator(t, iss, func(c *oidc.Config) {
		c.WrapTransport = func(next http.RoundTripper) http.RoundTripper {
			return roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls.Add(1)
				return next.RoundTrip(r)
			})
		}
	})
	if _, err := a.Authenticate(context.Background(), iss.sign(iss.claims())); err != nil {
		t.Fatal(err)
	}
	// discovery + JWKS
	if got := calls.Load(); got < 2 {
		t.Errorf("wrapped transport saw %d calls, want at least discovery and JWKS", got)
	}
}

func TestNew_HTTPTimeoutBoundsDiscovery(t *testing.T) {
	iss := newTestIssuer(t)
	a, err := oidc.New(context.Background(), oidc.Config{
		Issuer: iss.URL(), Audience: "a", HTTPTimeout: time.Second,
		WrapTransport: func(http.RoundTripper) http.RoundTripper {
			return roundTripFunc(func(r *http.Request) (*http.Response, error) {
				<-r.Context().Done() // never answers; only the client timeout ends it
				return nil, r.Context().Err()
			})
		},
	})
	if err == nil {
		t.Fatalf("New succeeded against a stalled issuer: %v", a)
	}
}

func TestDefaultHTTPTimeout(t *testing.T) {
	if oidc.DefaultHTTPTimeout != 10*time.Second {
		t.Errorf("DefaultHTTPTimeout = %v, want 10s", oidc.DefaultHTTPTimeout)
	}
}

func TestAuthenticate_SurvivesCancelledConstructionContext(t *testing.T) {
	iss := newTestIssuer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	a, err := oidc.New(ctx, oidc.Config{Issuer: iss.URL(), Audience: testAudience})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	// A JWKS refresh after the construction context is gone must still work.
	tok := iss.signWith("RS256", iss.key, "key-1", iss.claims())
	if _, err := a.Authenticate(context.Background(), tok); err != nil {
		t.Fatalf("Authenticate after the construction ctx was cancelled: %v", err)
	}
}
