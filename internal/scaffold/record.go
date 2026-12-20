package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// RecordPath is where Generate records, in the service it generated, the
// template release and the options it was generated with.
const RecordPath = "vogel.json"

// Record is the content of RecordPath. go.mod's vogel require moves with
// every upgrade of the library; Version stays the release whose boilerplate
// the service was copied from. Generating that release and a newer one with
// these options, and diffing the two, gives the template changes to apply.
type Record struct {
	Version string `json:"version"`
	Name    string `json:"name"`
	Owner   string `json:"owner"`
	Module  string `json:"module"`
	// Subdir is the service's path in a monorepo; empty for a standalone
	// repository.
	Subdir string `json:"subdir,omitempty"`
	Auth   string `json:"auth"`
	Authz  string `json:"authz"`
	// Components are the optional components kept, in manifest order.
	Components []string `json:"components"`
}

func (o *Options) writeRecord(dir string, res *Result) error {
	rec := Record{
		Version:    res.Version,
		Name:       o.Name,
		Owner:      o.Owner,
		Module:     o.Module,
		Subdir:     o.Subdir,
		Auth:       res.Auth,
		Authz:      res.Authz,
		Components: res.Kept,
	}
	if rec.Components == nil {
		rec.Components = []string{}
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, RecordPath), append(data, '\n'), 0o644) //nolint:gosec // generated project files are world-readable like the rest
}
