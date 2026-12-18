package scaffold

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateAuthz(t *testing.T) {
	for _, ok := range []string{"", "cerbos", "local"} {
		if err := ValidateAuthz(ok); err != nil {
			t.Errorf("ValidateAuthz(%q) = %v", ok, err)
		}
	}
	err := ValidateAuthz("opa")
	if err == nil || !strings.Contains(err.Error(), `unknown authz adapter "opa" (known: cerbos, local)`) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseManifestAuthzAdapters(t *testing.T) {
	const base = `{"modulePath":"m","authzAdapters":%s}`
	tests := []struct {
		name string
		json string
		want string
	}{
		{"cerbos is built in", `{"cerbos":{}}`, `"cerbos" is the default adapter`},
		{"bad name", `{"Open Policy":{}}`, "invalid authz adapter name"},
		{"file destination escapes", `{"local":{"files":{"../x":"a"}}}`, "invalid path"},
		{"file source escapes", `{"local":{"files":{"x":"/etc/passwd"}}}`, "invalid path"},
		{"remove path escapes", `{"local":{"remove":["../x"]}}`, "invalid path"},
		{"reserved component name", `{"local":{}}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseManifest(strings.NewReader(strings.Replace(base, "%s", tt.json, 1)))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
	_, err := ParseManifest(strings.NewReader(`{"modulePath":"m","components":[{"name":"authzlocal","prompt":"","default":true,"requires":[],"paths":[]}]}`))
	if err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Fatalf("err = %v, want the reserved component name to be rejected", err)
	}
}

func authzFile(t *testing.T, dir string) string {
	t.Helper()
	return readFile(t, filepath.Join(dir, "internal", "app", "authz.go"))
}

func TestGenerateDefaultAuthzIsCerbos(t *testing.T) {
	root := fakeVogelRoot(t)
	for _, authz := range []string{"", AuthzCerbos} {
		opts := baseOptions(t, root)
		opts.Authz = authz
		res, err := Generate(context.Background(), opts)
		if err != nil {
			t.Fatalf("Authz %q: %v", authz, err)
		}
		got := authzFile(t, opts.Dir)
		want := "package app\n\n// AuthzKind names the policy engine.\nconst AuthzKind = \"cerbos\"\n\n// AuthzHelp tells how it is configured.\nconst AuthzHelp = \"cerbos\"\n\n// Combo shows both adapter names.\nconst Combo = \"zitadel+cerbos\"\n"
		if got != want {
			t.Fatalf("Authz %q: authz.go =\n%s\nwant\n%s", authz, got, want)
		}
		assertNoMarkers(t, opts.Dir)
		if !strings.Contains(strings.Join(res.Kept, ","), "cerbos") {
			t.Fatalf("Kept = %v, want cerbos kept by default", res.Kept)
		}
		if _, err := os.Stat(filepath.Join(opts.Dir, "internal", "app", "legacy.txt")); err != nil {
			t.Fatalf("legacy.txt must stay with the default adapter: %v", err)
		}
		if _, err := os.Stat(filepath.Join(opts.Dir, "internal", "app", "policy.yaml")); !os.IsNotExist(err) {
			t.Fatal("policy.yaml belongs to the local adapter only")
		}
	}
}

func TestGenerateLocalAuthz(t *testing.T) {
	root := fakeVogelRoot(t)
	opts := baseOptions(t, root)
	opts.Authz = AuthzLocal
	opts.Select = func(m *Manifest) (Selection, error) { return Select(m, nil, []string{"cerbos"}, nil) }
	res, err := Generate(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	want := "package app\n\n// AuthzKind names the policy engine.\nconst AuthzKind = \"local\"\n\n// AuthzHelp tells how it is configured.\nconst AuthzHelp = \"billing-api policy file\"\n\n// Combo shows both adapter names.\nconst Combo = \"zitadel+local\"\n"
	if got := authzFile(t, opts.Dir); got != want {
		t.Fatalf("authz.go =\n%s\nwant\n%s", got, want)
	}
	assertNoMarkers(t, opts.Dir)
	if got := readFile(t, filepath.Join(opts.Dir, "internal", "app", "policy.yaml")); got != "roles:\n  admin: {}\n" {
		t.Fatalf("policy.yaml = %q", got)
	}
	if _, err := os.Stat(filepath.Join(opts.Dir, "internal", "app", "legacy.txt")); !os.IsNotExist(err) {
		t.Fatal("legacy.txt was not removed")
	}
	if _, err := os.Stat(filepath.Join(opts.Dir, "cerbos")); !os.IsNotExist(err) {
		t.Fatal("the cerbos component must be gone")
	}
	for _, name := range res.Kept {
		if name == "cerbos" || name == "local" || name == "authzlocal" {
			t.Fatalf("Kept = %v", res.Kept)
		}
	}
}

func TestGenerateLocalAuthzWithOIDC(t *testing.T) {
	root := fakeVogelRoot(t)
	opts := baseOptions(t, root)
	opts.Auth, opts.Authz = AuthOIDC, AuthzLocal
	opts.Select = func(m *Manifest) (Selection, error) { return Select(m, nil, []string{"cerbos"}, nil) }
	if _, err := Generate(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if got := authzFile(t, opts.Dir); !strings.Contains(got, `const Combo = "oidc+local"`) || !strings.Contains(got, `"local"`) {
		t.Fatalf("authz.go =\n%s", got)
	}
	auth := readFile(t, filepath.Join(opts.Dir, "internal", "app", "auth.go"))
	if !strings.Contains(auth, "OIDC_ISSUER") {
		t.Fatalf("auth.go not swapped:\n%s", auth)
	}
	assertNoMarkers(t, opts.Dir)
}

func TestGenerateOIDCKeepsCerbosAuthzSlotsDropped(t *testing.T) {
	root := fakeVogelRoot(t)
	opts := baseOptions(t, root)
	opts.Auth = AuthOIDC
	if _, err := Generate(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if got := authzFile(t, opts.Dir); !strings.Contains(got, `const AuthzKind = "cerbos"`) || !strings.Contains(got, `"oidc+cerbos"`) {
		t.Fatalf("authz.go =\n%s", got)
	}
}

func TestGenerateLocalAuthzRejectsKeepingCerbos(t *testing.T) {
	root := fakeVogelRoot(t)
	for name, sel := range map[string]func(*Manifest) (Selection, error){
		"explicit": func(m *Manifest) (Selection, error) { return Select(m, []string{"cerbos"}, nil, nil) },
		"default":  func(m *Manifest) (Selection, error) { return Select(m, nil, nil, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			opts := baseOptions(t, root)
			opts.Authz = AuthzLocal
			opts.Select = sel
			_, err := Generate(context.Background(), opts)
			var ue *UsageError
			if !errors.As(err, &ue) || !strings.Contains(err.Error(), "--authz local cannot keep the cerbos component") {
				t.Fatalf("err = %v", err)
			}
			if _, statErr := os.Stat(opts.Dir); !os.IsNotExist(statErr) {
				t.Fatal("target left behind")
			}
		})
	}
}

func TestGenerateAuthzDrift(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(t *testing.T, bp string)
		wantMsg string
	}{
		{"snippet missing", func(t *testing.T, bp string) {
			must(t, os.Remove(filepath.Join(bp, ".vogel", "authz", "local", "authz-const.snippet")))
		}, "authz-const.snippet"},
		{"file source missing", func(t *testing.T, bp string) {
			must(t, os.Remove(filepath.Join(bp, ".vogel", "authz", "local", "policy.yaml")))
		}, "policy.yaml"},
		{"file destination exists", func(t *testing.T, bp string) {
			mustWrite(t, filepath.Join(bp, "internal", "app", "policy.yaml"), "x", 0o644)
		}, "already exists"},
		{"removed path missing", func(t *testing.T, bp string) {
			must(t, os.Remove(filepath.Join(bp, "internal", "app", "legacy.txt")))
		}, "legacy.txt"},
		{"unknown slot", func(t *testing.T, bp string) {
			mustWrite(t, filepath.Join(bp, "internal", "app", "extra.go"), "package app\n\n// vogel:slot nope\n", 0o644)
		}, `unknown slot "nope"`},
		{"slot name shared with an auth adapter", func(t *testing.T, bp string) {
			p := filepath.Join(bp, ".vogel", "template.json")
			s := readFile(t, p)
			mustWrite(t, p, strings.Replace(s, `"authz-const": ".vogel/authz`, `"auth-const": ".vogel/authz`, 1), 0o644)
		}, `slot "auth-const" is defined by both`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := fakeVogelRoot(t)
			tt.mutate(t, filepath.Join(root, "examples", "boilerplate"))
			opts := baseOptions(t, root)
			opts.Auth, opts.Authz = AuthOIDC, AuthzLocal
			opts.Select = func(m *Manifest) (Selection, error) { return Select(m, nil, []string{"cerbos"}, nil) }
			_, err := Generate(context.Background(), opts)
			if err == nil || !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantMsg)
			}
		})
	}
}

func TestGenerateAuthzMissingFromTemplate(t *testing.T) {
	root := fakeVogelRoot(t)
	m := filepath.Join(root, "examples", "boilerplate", ".vogel", "template.json")
	data := readFile(t, m)
	start := strings.Index(data, `"authzAdapters"`)
	end := strings.Index(data, `"alwaysRemove"`)
	mustWrite(t, m, data[:start]+data[end:], 0o644)
	opts := baseOptions(t, root)
	opts.Authz = AuthzLocal
	opts.Select = func(m *Manifest) (Selection, error) { return Select(m, nil, []string{"cerbos"}, nil) }
	_, err := Generate(context.Background(), opts)
	var ue *UsageError
	if !errors.As(err, &ue) || !strings.Contains(err.Error(), `does not provide the "local" authz adapter`) {
		t.Fatalf("err = %v", err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
