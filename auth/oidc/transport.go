package oidc

import (
	"context"
	"errors"
	"net/http"
)

// issuerHTTPClient returns the bounded client used for every call to the
// provider: discovery and JWKS downloads.
func issuerHTTPClient(cfg Config) *http.Client {
	timeout := cfg.HTTPTimeout
	if timeout == 0 {
		timeout = DefaultHTTPTimeout
	}
	rt := http.DefaultTransport
	if cfg.WrapTransport != nil {
		rt = cfg.WrapTransport(rt)
	}
	return &http.Client{Timeout: timeout, Transport: &outageTransport{next: rt}}
}

// errProviderOutage marks a failed call to the provider: a transport error
// or a 5xx answer, as opposed to the provider answering that a token is bad.
var errProviderOutage = errors.New("identity provider unavailable")

// outageTransport turns a provider 5xx answer into an error wrapping
// errProviderOutage, so it can be told apart from an invalid token even
// though go-oidc flattens most of its errors into strings.
type outageTransport struct{ next http.RoundTripper }

func (t *outageTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(r)
	if err != nil {
		return nil, errors.Join(errProviderOutage, err)
	}
	if resp.StatusCode >= http.StatusInternalServerError {
		_ = resp.Body.Close()
		return nil, errors.Join(errProviderOutage, errors.New(resp.Status))
	}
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
