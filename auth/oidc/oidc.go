// Package oidc adapts any standards-compliant OpenID Connect provider
// (Google, Auth0, Keycloak, a self-hosted Zitadel, ...) to the
// auth.Authenticator port, verifying JWT access tokens locally.
//
// The provider's metadata is read once from its OIDC discovery document and
// its signing keys (JWKS) are cached in memory, refreshed when a token names
// a key ID the cache does not know. Verification delegates to
// github.com/coreos/go-oidc/v3, which checks the signature, the issuer, the
// audience and exp; this package pins the accepted algorithms, adds the nbf
// and iat checks with a small clock-skew leeway, and maps the claims to an
// auth.Principal.
//
// Calls to the provider are bounded: each has a timeout, response bodies are
// capped at 1 MiB, redirects are refused, and key set downloads are spaced at
// least Config.JWKSRefreshMinInterval apart so that tokens with unknown or
// forged key IDs cannot make the service hammer the provider.
//
// Unlike auth/zitadel it knows nothing about a particular provider: roles
// come from a configurable claim and there is no introspection mode.
package oidc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"

	"github.com/kafeiih/vogel/auth"
)

// Config holds the settings needed to construct an Authenticator.
type Config struct {
	// Issuer is the provider's issuer URL exactly as it appears in the "iss"
	// claim and in its discovery document, e.g. "https://accounts.google.com",
	// "https://my-tenant.auth0.com/" (Auth0 keeps the trailing slash) or
	// "https://keycloak.example.com/realms/app". It may have a path but not
	// user info, a query or a fragment. An "http://" URL is accepted only for
	// a loopback host ("localhost", 127.0.0.1, ::1), for local development.
	Issuer string

	// Audience is the value the token's "aud" claim must contain, normally
	// the API identifier or client ID registered at the provider. Required:
	// without it any token the provider issues for another application
	// would be accepted.
	Audience string

	// RolesClaim is the claim that carries the user's roles. A dotted path
	// reaches into nested objects: "roles" reads a top-level claim and
	// "realm_access.roles" the "roles" member of "realm_access" (Keycloak).
	// A claim whose literal name contains dots, such as
	// "https://example.com/roles", is read as is when present. The value
	// may be a JSON array of strings or a space-separated string. Empty
	// means no roles: Principal.Roles stays empty.
	RolesClaim string

	// HTTPTimeout bounds each request to the provider: discovery and every
	// JWKS download (on first use and whenever an unknown key ID forces a
	// refresh). Zero means DefaultHTTPTimeout; negative is a construction
	// error. Without it a stalled provider could hang token validation.
	HTTPTimeout time.Duration

	// WrapTransport, if set, wraps the http.RoundTripper of every call to
	// the provider; it receives http.DefaultTransport. The HTTPTimeout still
	// applies. otelhttp.NewTransport fits it, to trace those calls.
	WrapTransport func(http.RoundTripper) http.RoundTripper

	// JWKSRefreshMinInterval is the shortest time between two downloads of
	// the provider's key set after the first. A token whose key ID is not in
	// the cache, or whose signature fails against it, would otherwise
	// trigger a download on every request, which anyone could use to make
	// this service hammer the provider. While the interval has not passed
	// such a token is rejected as unauthenticated without a network call,
	// so after a key rotation new tokens are accepted at most this long
	// after the first one that names the new key. Zero means
	// DefaultJWKSRefreshMinInterval; negative is a construction error.
	JWKSRefreshMinInterval time.Duration
}

// DefaultJWKSRefreshMinInterval is the JWKSRefreshMinInterval used when it is
// zero.
const DefaultJWKSRefreshMinInterval = 30 * time.Second

// DefaultHTTPTimeout is the per-request timeout used when Config.HTTPTimeout
// is zero.
const DefaultHTTPTimeout = 10 * time.Second

// clockSkewLeeway tolerates clock skew between the provider and this service
// when checking exp, nbf and iat. One minute matches auth/zitadel.
const clockSkewLeeway = time.Minute

// Authenticator implements auth.Authenticator with local JWT verification.
type Authenticator struct {
	verifier   *gooidc.IDTokenVerifier
	rolesPath  []string
	rolesClaim string
	now        func() time.Time
	gate       *refreshGate
}

// New discovers the provider at cfg.Issuer and creates an Authenticator for
// tokens whose audience is cfg.Audience. ctx bounds the discovery request
// only; the key set refreshes that happen later are not tied to it.
func New(ctx context.Context, cfg Config) (*Authenticator, error) {
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}
	gate := newRefreshGate(cfg)
	client := issuerHTTPClient(cfg, gate)
	discoveryCtx := gooidc.ClientContext(ctx, client)
	provider, err := gooidc.NewProvider(discoveryCtx, cfg.Issuer)
	if err != nil {
		return nil, fmt.Errorf("auth/oidc: discovering %s: %w", cfg.Issuer, err)
	}
	var meta struct {
		JWKSURI string `json:"jwks_uri"`
	}
	if err := provider.Claims(&meta); err != nil {
		return nil, fmt.Errorf("auth/oidc: reading the discovery document: %w", err)
	}
	if meta.JWKSURI == "" {
		return nil, errors.New("auth/oidc: the discovery document has no jwks_uri")
	}
	if err := checkJWKSURI(cfg.Issuer, meta.JWKSURI); err != nil {
		return nil, err
	}
	gate.jwksURL = meta.JWKSURI
	return build(cfg, client, meta.JWKSURI, gate), nil
}

// build assembles the Authenticator for an already validated cfg.
func build(cfg Config, client *http.Client, jwksURI string, gate *refreshGate) *Authenticator {
	keys := &keySet{inner: gooidc.NewRemoteKeySet(gooidc.ClientContext(context.Background(), client), jwksURI)}
	a := &Authenticator{now: time.Now, rolesClaim: cfg.RolesClaim, gate: gate}
	a.verifier = gooidc.NewVerifier(cfg.Issuer, keys, &gooidc.Config{
		ClientID:             cfg.Audience,
		SupportedSigningAlgs: acceptedSigningAlgorithms(),
		// exp is checked against a clock shifted back by the leeway, so a
		// token that expired a few seconds ago is still accepted.
		Now: func() time.Time { return a.now().Add(-clockSkewLeeway) },
	})
	if cfg.RolesClaim != "" {
		a.rolesPath = strings.Split(cfg.RolesClaim, ".")
	}
	return a
}

func newRefreshGate(cfg Config) *refreshGate {
	interval := cfg.JWKSRefreshMinInterval
	if interval == 0 {
		interval = DefaultJWKSRefreshMinInterval
	}
	return &refreshGate{minInterval: interval, now: time.Now}
}

// acceptedSigningAlgorithms returns the only JWS algorithms the verifier
// accepts, as a fresh slice. They equal auth/zitadel's list; "none" and the
// HMAC algorithms are never accepted, which rules out the algorithm-confusion
// attack of an HS256 token keyed with the provider's public key.
func acceptedSigningAlgorithms() []string {
	return []string{"RS256", "ES256", "PS256"}
}

// Authenticate implements auth.Authenticator.
//
// token is the bare bearer token, with any "Bearer " prefix already stripped
// by the caller (httpx/middleware.Authenticate). Failures wrap one of the
// auth sentinel errors: auth.ErrServiceUnavailable when the provider's keys
// could not be fetched (outage, timeout, 5xx), auth.ErrUnauthenticated for
// any invalid token.
func (a *Authenticator) Authenticate(ctx context.Context, token string) (*auth.Principal, error) {
	probe := &outageProbe{}
	idToken, err := a.verifier.Verify(context.WithValue(ctx, probeKey{}, probe), token)
	if err != nil {
		if probe.hit {
			return nil, fmt.Errorf("auth/oidc: %w: %w", auth.ErrServiceUnavailable, err)
		}
		return nil, fmt.Errorf("auth/oidc: %w: %w", auth.ErrUnauthenticated, err)
	}
	if idToken.Subject == "" {
		return nil, fmt.Errorf("auth/oidc: %w: token has no subject", auth.ErrUnauthenticated)
	}

	var claims map[string]any
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("auth/oidc: %w: reading claims: %w", auth.ErrUnauthenticated, err)
	}
	if err := a.checkTimes(idToken, claims); err != nil {
		return nil, fmt.Errorf("auth/oidc: %w: %w", auth.ErrUnauthenticated, err)
	}

	return &auth.Principal{
		UserID:   idToken.Subject,
		Username: pickUsername(claims),
		Roles:    extractRoles(claims, a.rolesPath),
	}, nil
}

// checkTimes rejects a token whose nbf or iat is later than now plus the
// leeway. go-oidc has a fixed five-minute nbf tolerance and no iat check.
func (a *Authenticator) checkTimes(t *gooidc.IDToken, claims map[string]any) error {
	limit := a.now().Add(clockSkewLeeway)
	if nbf, ok := numericDate(claims["nbf"]); ok && nbf.After(limit) {
		return errors.New("token not valid yet (nbf)")
	}
	if !t.IssuedAt.IsZero() && t.IssuedAt.After(limit) {
		return errors.New("token issued in the future (iat)")
	}
	return nil
}

func numericDate(v any) (time.Time, bool) {
	f, ok := v.(float64)
	if !ok {
		return time.Time{}, false
	}
	return time.Unix(int64(f), 0), true
}

// pickUsername prefers the standard preferred_username claim and falls back
// to email.
func pickUsername(claims map[string]any) string {
	for _, name := range []string{"preferred_username", "email"} {
		if s, ok := claims[name].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// extractRoles reads the roles claim at path. The whole configured name is
// tried as a literal key first, so claims such as "https://example.com/roles"
// work; otherwise the path is walked through nested objects. A missing claim
// or one of an unexpected type yields no roles, never an error.
func extractRoles(claims map[string]any, path []string) []string {
	if len(path) == 0 {
		return nil
	}
	v, ok := claims[strings.Join(path, ".")]
	if !ok {
		var cur any = claims
		for _, seg := range path {
			m, isMap := cur.(map[string]any)
			if !isMap {
				return nil
			}
			if cur, ok = m[seg]; !ok {
				return nil
			}
		}
		v = cur
	}
	switch r := v.(type) {
	case string:
		return strings.Fields(r)
	case []any:
		var roles []string
		for _, item := range r {
			if s, isString := item.(string); isString && s != "" {
				roles = append(roles, s)
			}
		}
		return roles
	}
	return nil
}

func validateConfig(cfg Config) error {
	if cfg.Issuer == "" {
		return errors.New("auth/oidc: issuer is required")
	}
	if cfg.Audience == "" {
		return errors.New("auth/oidc: audience is required")
	}
	if cfg.HTTPTimeout < 0 {
		return errors.New("auth/oidc: HTTP timeout must not be negative")
	}
	if cfg.JWKSRefreshMinInterval < 0 {
		return errors.New("auth/oidc: JWKS refresh interval must not be negative")
	}
	for _, seg := range strings.Split(cfg.RolesClaim, ".") {
		if cfg.RolesClaim != "" && seg == "" {
			return fmt.Errorf("auth/oidc: roles claim %q has an empty path segment", cfg.RolesClaim)
		}
	}
	return checkIssuerURL(cfg.Issuer)
}

// checkIssuerURL applies the transport rules every URL fetched from the
// provider must meet.
func checkIssuerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("auth/oidc: invalid issuer %q: %w", raw, err)
	}
	switch {
	case u.Scheme != "https" && u.Scheme != "http":
		return fmt.Errorf("auth/oidc: issuer %q: scheme must be \"https\" or \"http\"", raw)
	case u.Hostname() == "":
		return fmt.Errorf("auth/oidc: issuer %q has no host", raw)
	case u.User != nil:
		return fmt.Errorf("auth/oidc: issuer %q must not have user info", raw)
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return fmt.Errorf("auth/oidc: issuer %q must not have a query or fragment", raw)
	}
	// Over plain http a network attacker could serve a forged JWKS and mint
	// tokens Authenticate accepts, so http is kept to a local issuer.
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return fmt.Errorf("auth/oidc: issuer %q: http is only allowed for a loopback host; use https", raw)
	}
	return nil
}

// checkJWKSURI refuses a discovery document that points the key download
// somewhere less safe than the issuer itself (e.g. an http URL for an https
// issuer), which would let a network attacker forge keys.
func checkJWKSURI(issuer, jwksURI string) error {
	iu, _ := url.Parse(issuer)
	ju, err := url.Parse(jwksURI)
	if err != nil {
		return fmt.Errorf("auth/oidc: invalid jwks_uri %q: %w", jwksURI, err)
	}
	if ju.Scheme != "https" && (ju.Scheme != "http" || !isLoopbackHost(ju.Hostname())) {
		return fmt.Errorf("auth/oidc: jwks_uri %q: scheme must be https (http only for a loopback host)", jwksURI)
	}
	if iu != nil && iu.Scheme == "https" && ju.Scheme != "https" {
		return fmt.Errorf("auth/oidc: jwks_uri %q is not https although the issuer is", jwksURI)
	}
	return nil
}

// isLoopbackHost reports whether host is "localhost" or a loopback IP.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
