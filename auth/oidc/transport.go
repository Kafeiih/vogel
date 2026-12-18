package oidc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

// maxResponseBytes caps every response read from the provider (discovery
// document and JWKS): real ones are a few KiB, and an unbounded read would let
// a hostile or broken endpoint exhaust memory.
const maxResponseBytes = 1 << 20

var (
	errResponseTooLarge = errors.New("response body too large")
	errRedirect         = errors.New("redirects are not followed")
	// errRefreshThrottled is returned, without any network call, for a JWKS
	// refetch that comes too soon after the previous one.
	errRefreshThrottled = errors.New("JWKS refresh throttled")
)

// issuerHTTPClient returns the bounded client used for every call to the
// provider: discovery and JWKS downloads. It times out, refuses redirects
// (a provider has no reason to redirect these, and following one would let it
// point this service at an arbitrary URL), caps response bodies and throttles
// JWKS refetches through gate.
func issuerHTTPClient(cfg Config, gate *refreshGate) *http.Client {
	timeout := cfg.HTTPTimeout
	if timeout == 0 {
		timeout = DefaultHTTPTimeout
	}
	rt := http.DefaultTransport
	if cfg.WrapTransport != nil {
		rt = cfg.WrapTransport(rt)
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: &outageTransport{next: rt, gate: gate},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.Join(errProviderOutage, errRedirect)
		},
	}
}

// refreshGate spaces out JWKS downloads. go-oidc downloads the key set again
// whenever a token names an unknown key ID or fails verification, so without
// a gate anyone able to send a request could make this service call the
// provider on every one of them.
type refreshGate struct {
	mu          sync.Mutex
	jwksURL     string
	minInterval time.Duration
	now         func() time.Time
	last        time.Time
	fetched     bool
}

// allow reports whether a JWKS download may start now, and records it when it
// may. The first download is always allowed.
func (g *refreshGate) allow() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if g.fetched && now.Sub(g.last) < g.minInterval {
		return false
	}
	g.last, g.fetched = now, true
	return true
}

// errProviderOutage marks a failed call to the provider: a transport error,
// an oversized body, a refused redirect or a 5xx answer, as opposed to the
// provider answering that a token is bad.
var errProviderOutage = errors.New("identity provider unavailable")

// outageTransport tags provider failures with errProviderOutage so they can
// be told apart from an invalid token even though go-oidc flattens most of
// its errors into strings, caps response bodies, and applies the gate to JWKS
// downloads.
type outageTransport struct {
	next http.RoundTripper
	gate *refreshGate
}

func (t *outageTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.gate.jwksURL != "" && r.URL.String() == t.gate.jwksURL && !t.gate.allow() {
		return nil, errRefreshThrottled
	}
	resp, err := t.next.RoundTrip(r)
	if err != nil {
		return nil, errors.Join(errProviderOutage, err)
	}
	if resp.StatusCode >= http.StatusInternalServerError {
		_ = resp.Body.Close()
		return nil, errors.Join(errProviderOutage, errors.New(resp.Status))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	_ = resp.Body.Close()
	if err != nil {
		return nil, errors.Join(errProviderOutage, err)
	}
	if len(body) > maxResponseBytes {
		return nil, errors.Join(errProviderOutage, errResponseTooLarge)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	return resp, nil
}

// probeKey carries an *outageProbe in the context of one Authenticate call.
type probeKey struct{}

// outageProbe records whether a key fetch failed because of an outage during
// one verification. go-oidc wraps the error with %v on its way out, so the
// type is lost; keySet notes it here before that happens.
type outageProbe struct{ hit bool }

// keySet wraps go-oidc's remote key set to record outages in the probe.
type keySet struct {
	inner interface {
		VerifySignature(ctx context.Context, jwt string) ([]byte, error)
	}
}

func (k *keySet) VerifySignature(ctx context.Context, jwt string) ([]byte, error) {
	payload, err := k.inner.VerifySignature(ctx, jwt)
	if err != nil && errors.Is(err, errProviderOutage) {
		if p, ok := ctx.Value(probeKey{}).(*outageProbe); ok {
			p.hit = true
		}
	}
	return payload, err
}
