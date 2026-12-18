package oidc_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const testAudience = "my-api"

// testIssuer is a local OIDC provider: discovery document, JWKS and a token
// signer. It listens on loopback over plain http, which the adapter accepts
// for local issuers only.
type testIssuer struct {
	t   *testing.T
	srv *httptest.Server
	key *rsa.PrivateKey
	kid string

	jwksHits atomic.Int32
	// jwksStatus, when non-zero, is the status the JWKS endpoint answers.
	jwksStatus atomic.Int32
	// jwksRedirect makes the JWKS endpoint answer 302 to /jwks-real.
	jwksRedirect atomic.Bool
	jwksRealHits atomic.Int32
	// jwksHuge and discoveryHuge make those endpoints answer 2 MiB.
	jwksHuge      atomic.Bool
	discoveryHuge atomic.Bool
	// keys is the JWKS currently served.
	keys atomic.Pointer[jose.JSONWebKeySet]
}

func newTestIssuer(t *testing.T) *testIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	iss := &testIssuer{t: t, key: key, kid: "key-1"}
	iss.keys.Store(&jose.JSONWebKeySet{Keys: []jose.JSONWebKey{iss.publicJWK(key.Public(), iss.kid)}})

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if iss.discoveryHuge.Load() {
			writeHuge(w)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                iss.URL(),
			"jwks_uri":                              iss.URL() + "/jwks",
			"authorization_endpoint":                iss.URL() + "/authorize",
			"token_endpoint":                        iss.URL() + "/token",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		iss.jwksHits.Add(1)
		if iss.jwksRedirect.Load() {
			http.Redirect(w, &http.Request{}, "/jwks-real", http.StatusFound)
			return
		}
		if iss.jwksHuge.Load() {
			writeHuge(w)
			return
		}
		if st := int(iss.jwksStatus.Load()); st != 0 {
			http.Error(w, "boom", st)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(iss.keys.Load())
	})
	mux.HandleFunc("/jwks-real", func(w http.ResponseWriter, _ *http.Request) {
		iss.jwksRealHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(iss.keys.Load())
	})
	iss.srv = httptest.NewServer(mux)
	t.Cleanup(iss.srv.Close)
	return iss
}

func (i *testIssuer) URL() string { return i.srv.URL }

func (i *testIssuer) publicJWK(pub any, kid string) jose.JSONWebKey {
	return jose.JSONWebKey{Key: pub, KeyID: kid, Algorithm: "RS256", Use: "sig"}
}

// claims returns a valid claim set for subject "user-1".
func (i *testIssuer) claims() map[string]any {
	now := time.Now()
	return map[string]any{
		"iss":                i.URL(),
		"sub":                "user-1",
		"aud":                []string{testAudience},
		"exp":                now.Add(time.Hour).Unix(),
		"iat":                now.Unix(),
		"preferred_username": "alice",
	}
}

// sign signs claims with the issuer's key.
func (i *testIssuer) sign(claims map[string]any) string {
	return i.signWith(jose.RS256, i.key, i.kid, claims)
}

func (i *testIssuer) signWith(alg jose.SignatureAlgorithm, key any, kid string, claims map[string]any) string {
	i.t.Helper()
	opts := (&jose.SignerOptions{}).WithType("JWT")
	if kid != "" {
		opts = opts.WithHeader(jose.HeaderKey("kid"), kid)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: key}, opts)
	if err != nil {
		i.t.Fatal(err)
	}
	tok, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		i.t.Fatal(err)
	}
	return tok
}

// signES256 signs with a freshly generated EC key that is not in the JWKS.
func (i *testIssuer) signUnknownKey(claims map[string]any) string {
	i.t.Helper()
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		i.t.Fatal(err)
	}
	return i.signWith(jose.RS256, other, i.kid, claims)
}

// signES256 signs with an EC key and publishes it under kid in the JWKS.
func (i *testIssuer) signES256(claims map[string]any) string {
	i.t.Helper()
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		i.t.Fatal(err)
	}
	jwk := jose.JSONWebKey{Key: ec.Public(), KeyID: "ec-1", Algorithm: "ES256", Use: "sig"}
	set := i.keys.Load()
	i.keys.Store(&jose.JSONWebKeySet{Keys: append(append([]jose.JSONWebKey{}, set.Keys...), jwk)})
	return i.signWith(jose.ES256, ec, "ec-1", claims)
}

// unsignedNone builds a token with alg "none" and an empty signature.
func unsignedNone(claims map[string]any) string {
	enc := base64.RawURLEncoding
	header, _ := json.Marshal(map[string]any{"alg": "none", "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	return enc.EncodeToString(header) + "." + enc.EncodeToString(payload) + "."
}

// hs256WithPublicKey forges an HS256 token keyed with the issuer's public
// key bytes (the algorithm-confusion attack).
func (i *testIssuer) hs256WithPublicKey(claims map[string]any) string {
	i.t.Helper()
	secret := i.key.N.Bytes()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: secret},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader(jose.HeaderKey("kid"), i.kid))
	if err != nil {
		i.t.Fatal(err)
	}
	tok, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		i.t.Fatal(err)
	}
	return tok
}

// writeHuge answers a syntactically valid JSON document of 2 MiB.
func writeHuge(w http.ResponseWriter) {
	_, _ = w.Write([]byte(`{"keys":[],"pad":"`))
	_, _ = w.Write(bytes.Repeat([]byte("a"), 2<<20))
	_, _ = w.Write([]byte(`"}`))
}
