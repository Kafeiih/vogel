package scaffold

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripMarkersWithSlots(t *testing.T) {
	selection := map[string]bool{"zitadel": false, "oidc": true}
	slots := map[string]string{"auth": "oidc line\n"}

	tests := []struct {
		name  string
		in    string
		slots map[string]string
		want  string
	}{
		{"slot replaced by its snippet", "a\n// vogel:slot auth\nb\n", slots, "a\noidc line\nb\n"},
		{"slot indentation is dropped with the marker line", "a\n\t// vogel:slot auth\nb\n", slots, "a\noidc line\nb\n"},
		{"markdown and hash syntaxes", "<!-- vogel:slot auth -->\n# vogel:slot auth\n", slots, "oidc line\noidc line\n"},
		{"snippet without final newline gets one", "// vogel:slot auth\nb\n", map[string]string{"auth": "x"}, "x\nb\n"},
		{"empty snippet leaves nothing", "a\n// vogel:slot auth\nb\n", map[string]string{"auth": ""}, "a\nb\n"},
		{"slot inside a deselected block is dropped", "// vogel:component zitadel begin\n// vogel:slot auth\n// vogel:component zitadel end\nz\n", slots, "z\n"},
		{"no slots drops every slot", "a\n// vogel:slot auth\nb\n", nil, "a\nb\n"},
		{"snippet markers follow the selection", "// vogel:slot auth\n", map[string]string{"auth": "a\n// vogel:component zitadel begin\nz\n// vogel:component zitadel end\n// vogel:component oidc begin\no\n// vogel:component oidc end\n"}, "a\no\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := StripMarkersWith([]byte(tt.in), selection, tt.slots)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStripMarkersWithSlotErrors(t *testing.T) {
	selection := map[string]bool{"zitadel": true}
	tests := []struct {
		name  string
		in    string
		slots map[string]string
		want  string
	}{
		{"slot the adapter does not define", "// vogel:slot other\n", map[string]string{"auth": "x"}, `unknown slot "other"`},
		{"malformed slot", "// vogel:slot Auth\n", nil, "malformed marker"},
		{"slot with begin", "// vogel:slot auth begin\n", nil, "malformed marker"},
		{"html slot not closed", "<!-- vogel:slot auth\n", nil, "malformed marker"},
		{"snippet with a broken marker", "x\n// vogel:slot auth\n", map[string]string{"auth": "// vogel:component zitadel begin\n"}, `slot "auth" snippet: vogel:component zitadel begin is never closed`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := StripMarkersWith([]byte(tt.in), selection, tt.slots)
			var me *MarkerError
			if !errors.As(err, &me) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want a MarkerError containing %q", err, tt.want)
			}
		})
	}
}

func TestStripMarkersKeepsSlotFreeBehavior(t *testing.T) {
	got, err := StripMarkers([]byte("a\n// vogel:slot auth\nb\n"), map[string]bool{})
	if err != nil || string(got) != "a\nb\n" {
		t.Fatalf("StripMarkers = %q, %v", got, err)
	}
}

func TestParseManifestAuthAdapters(t *testing.T) {
	const base = `{"modulePath":"m","authAdapters":%s}`
	tests := []struct {
		name string
		json string
		want string
	}{
		{"zitadel is built in", `{"zitadel":{}}`, `"zitadel" is the default adapter`},
		{"bad adapter name", `{"Open ID":{}}`, "invalid auth adapter name"},
		{"slot path escapes", `{"oidc":{"slots":{"a":"../x"}}}`, "invalid path"},
		{"bad slot name", `{"oidc":{"slots":{"A b":"x.snippet"}}}`, "invalid slot name"},
		{"bad replacement path", `{"oidc":{"replacements":[{"path":"/abs","from":"a","to":"b"}]}}`, "invalid path"},
		{"empty replacement from", `{"oidc":{"replacements":[{"path":"a","from":"","to":"b"}]}}`, "from must not be empty"},
		{"unknown field", `{"oidc":{"files":{}}}`, "unknown field"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseManifest(strings.NewReader(strings.Replace(base, "%s", tt.json, 1)))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestGenerateDefaultAuthIsZitadel(t *testing.T) {
	root := fakeVogelRoot(t)
	for _, auth := range []string{"", AuthZitadel} {
		opts := baseOptions(t, root)
		opts.Auth = auth
		if _, err := Generate(context.Background(), opts); err != nil {
			t.Fatalf("Auth %q: %v", auth, err)
		}
		got := readFile(t, filepath.Join(opts.Dir, "internal", "app", "auth.go"))
		want := "package app\n\n// AuthEnv names the variable that holds the issuer.\nconst AuthEnv = \"ZITADEL_ISSUER\"\n\n// AuthHelp tells which variable to set.\nconst AuthHelp = \"set ZITADEL_CLIENT_ID\"\n"
		if got != want {
			t.Fatalf("Auth %q: auth.go =\n%s\nwant\n%s", auth, got, want)
		}
		assertNoMarkers(t, opts.Dir)
	}
}

func TestGenerateOIDCAuth(t *testing.T) {
	root := fakeVogelRoot(t)
	opts := baseOptions(t, root)
	opts.Auth = "oidc"
	res, err := Generate(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	got := readFile(t, filepath.Join(opts.Dir, "internal", "app", "auth.go"))
	want := "package app\n\n// AuthEnv names the variable that holds the issuer.\nconst AuthEnv = \"OIDC_ISSUER\"\n\n// AuthHelp tells which variable to set.\nconst AuthHelp = \"set OIDC_AUDIENCE for billing-api\"\n"
	if got != want {
		t.Fatalf("auth.go =\n%s\nwant\n%s", got, want)
	}
	assertNoMarkers(t, opts.Dir)
	if _, err := os.Stat(filepath.Join(opts.Dir, ".vogel")); !os.IsNotExist(err) {
		t.Fatal(".vogel was not removed")
	}
	// The auth adapter is not an optional component: it must not show up in
	// the kept/removed lists.
	for _, name := range append(res.Kept, res.Removed...) {
		if name == "zitadel" || name == "oidc" {
			t.Fatalf("auth adapter %q listed as a component", name)
		}
	}
}

func TestGenerateRejectsUnknownAuth(t *testing.T) {
	root := fakeVogelRoot(t)
	opts := baseOptions(t, root)
	opts.Auth = "saml"
	_, err := Generate(context.Background(), opts)
	var ue *UsageError
	if !errors.As(err, &ue) || !strings.Contains(err.Error(), `unknown auth adapter "saml"`) || !strings.Contains(err.Error(), "oidc, zitadel") {
		t.Fatalf("err = %v, want a usage error naming the known adapters", err)
	}
	if _, statErr := os.Stat(opts.Dir); !os.IsNotExist(statErr) {
		t.Fatalf("target should not be created for a bad --auth: %v", statErr)
	}
}

func TestGenerateAuthMissingFromTemplate(t *testing.T) {
	root := fakeVogelRoot(t)
	m := filepath.Join(root, "examples", "boilerplate", ".vogel", "template.json")
	data := readFile(t, m)
	start := strings.Index(data, `"authAdapters"`)
	end := strings.Index(data, `"alwaysRemove"`)
	mustWrite(t, m, data[:start]+data[end:], 0o644)

	opts := baseOptions(t, root)
	opts.Auth = "oidc"
	_, err := Generate(context.Background(), opts)
	var ue *UsageError
	if !errors.As(err, &ue) || !strings.Contains(err.Error(), `does not provide the "oidc" auth adapter`) {
		t.Fatalf("err = %v, want a usage error saying the template lacks the adapter", err)
	}
}

func TestGenerateAuthSnippetMissing(t *testing.T) {
	root := fakeVogelRoot(t)
	if err := os.Remove(filepath.Join(root, "examples", "boilerplate", ".vogel", "auth", "oidc", "auth-const.snippet")); err != nil {
		t.Fatal(err)
	}
	opts := baseOptions(t, root)
	opts.Auth = "oidc"
	_, err := Generate(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "auth-const.snippet") {
		t.Fatalf("err = %v, want it to name the missing snippet", err)
	}
}

func TestGenerateSlotWithoutSnippet(t *testing.T) {
	root := fakeVogelRoot(t)
	mustWrite(t, filepath.Join(root, "examples", "boilerplate", "internal", "app", "extra.go"), "package app\n\n// vogel:slot not-defined\n", 0o644)
	opts := baseOptions(t, root)
	opts.Auth = "oidc"
	_, err := Generate(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), `unknown slot "not-defined"`) || !strings.Contains(err.Error(), "extra.go") {
		t.Fatalf("err = %v, want the unknown slot in extra.go", err)
	}
}
