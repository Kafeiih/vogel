package scaffold

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readRecord(t *testing.T, dir string) (Record, string) {
	t.Helper()
	raw := readFile(t, filepath.Join(dir, RecordPath))
	var rec Record
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		t.Fatalf("%s is not a Record: %v\n%s", RecordPath, err, raw)
	}
	return rec, raw
}

func TestGenerateRecordsTheTemplateAndOptions(t *testing.T) {
	opts := baseOptions(t, fakeVogelRoot(t))
	if _, err := Generate(context.Background(), opts); err != nil {
		t.Fatal(err)
	}

	rec, raw := readRecord(t, opts.Dir)
	want := Record{
		Version:    "v0.9.0",
		Name:       "billing-api",
		Owner:      "Acme",
		Module:     "github.com/acme/billing-api",
		Auth:       AuthZitadel,
		Authz:      AuthzCerbos,
		Components: []string{"worker", "notification", "cerbos"},
	}
	if !reflect.DeepEqual(rec, want) {
		t.Fatalf("%s = %+v, want %+v", RecordPath, rec, want)
	}
	if strings.Contains(raw, "subdir") {
		t.Fatalf("a standalone repository records no subdir:\n%s", raw)
	}
	if !strings.HasSuffix(raw, "}\n") {
		t.Fatalf("%s does not end in a newline:\n%q", RecordPath, raw)
	}
}

func TestGenerateRecordsTheAdaptersAndDeselectedComponents(t *testing.T) {
	opts := baseOptions(t, fakeVogelRoot(t))
	opts.Version = "v0.10.0"
	opts.Auth, opts.Authz = AuthOIDC, AuthzLocal
	opts.Select = func(m *Manifest) (Selection, error) { return Select(m, nil, []string{"cerbos"}, nil) }
	if _, err := Generate(context.Background(), opts); err != nil {
		t.Fatal(err)
	}

	rec, _ := readRecord(t, opts.Dir)
	if rec.Version != "v0.10.0" || rec.Auth != AuthOIDC || rec.Authz != AuthzLocal {
		t.Fatalf("version/auth/authz = %s/%s/%s, want v0.10.0/oidc/local", rec.Version, rec.Auth, rec.Authz)
	}
	if got := strings.Join(rec.Components, ","); got != "worker,notification" {
		t.Fatalf("components = %s, want worker,notification", got)
	}
}

func TestGenerateSubdirRecordsTheSubdirInTheService(t *testing.T) {
	opts, monorepo := subdirOptions(t, realBoilerplateRoot(t))
	if _, err := Generate(context.Background(), opts); err != nil {
		t.Fatal(err)
	}

	rec, _ := readRecord(t, opts.Dir)
	if rec.Subdir != "services/api" {
		t.Fatalf("subdir = %q, want services/api", rec.Subdir)
	}
	if _, err := os.Stat(filepath.Join(monorepo, RecordPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s was written at the repository root; it belongs to the service", RecordPath)
	}
}
