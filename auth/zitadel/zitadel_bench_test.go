package zitadel

import (
	"context"
	"testing"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/zitadel-go/v3/pkg/authorization"
	"github.com/zitadel/zitadel-go/v3/pkg/authorization/oauth"
	"github.com/zitadel/zitadel-go/v3/pkg/zitadel"
)

// BenchmarkAuthenticate measures Authenticator.Authenticate on a successful
// token check with a canned verifier (fakeVerifier), so it covers vogel's own
// work and no network: the Bearer prefix, claim checks, and the Principal
// built from the username and role claims. It is hot because it runs once per
// authenticated request.
func BenchmarkAuthenticate(b *testing.B) {
	authCtx := &oauth.IntrospectionContext{
		IntrospectionResponse: oidc.IntrospectionResponse{
			Active:  true,
			Subject: "user-1",
			Claims: map[string]any{
				"urn:zitadel:iam:org:project:roles": map[string]any{
					"admin":  map[string]any{"org-1": "Org 1"},
					"editor": map[string]any{"org-1": "Org 1"},
				},
			},
		},
	}
	authCtx.PreferredUsername = "alice"
	az, err := authorization.New(
		context.Background(),
		zitadel.New("https://example.zitadel.cloud"),
		func(context.Context, *zitadel.Zitadel) (authorization.Verifier[*oauth.IntrospectionContext], error) {
			return &fakeVerifier{ctx: authCtx}, nil
		},
	)
	if err != nil {
		b.Fatal(err)
	}
	a := newFromAuthorizer(az, Config{ClientID: "client-1"}, nil)
	ctx := context.Background()

	b.ReportAllocs()
	for b.Loop() {
		if _, err := a.Authenticate(ctx, "token"); err != nil {
			b.Fatal(err)
		}
	}
}
