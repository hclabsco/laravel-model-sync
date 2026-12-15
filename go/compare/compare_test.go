package compare_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/hclabsco/laravel-model-sync/go/compare"
)

// vector is one conformance case shared with the Rust edition: models as the
// loader reads them, columns as the database reports them, and the drifts a
// correct comparison returns, written by hand.
type vector struct {
	Description string                      `json:"description"`
	Models      []compare.Model             `json:"models"`
	Tables      map[string][]compare.Column `json:"tables"`
	Want        []compare.Drift             `json:"want"`
}

func TestConformanceVectors(t *testing.T) {
	paths, err := filepath.Glob("../../conformance/vectors/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no conformance vectors found: %v", err)
	}

	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var v vector
			if err := json.Unmarshal(raw, &v); err != nil {
				t.Fatal(err)
			}

			got := compare.Compare(v.Models, v.Tables)

			if !slices.EqualFunc(identities(got), identities(v.Want), func(a, b compare.Drift) bool { return a == b }) {
				t.Errorf("%s\n got: %+v\nwant: %+v", v.Description, identities(got), identities(v.Want))
			}
		})
	}
}

// identities keeps the fields a vector pins down; messages and positions are
// tested where they are rendered.
func identities(drifts []compare.Drift) []compare.Drift {
	out := make([]compare.Drift, 0, len(drifts))
	for _, d := range drifts {
		out = append(out, compare.Drift{Level: d.Level, Kind: d.Kind, Model: d.Model, Table: d.Table, Field: d.Field, Column: d.Column})
	}

	return out
}
