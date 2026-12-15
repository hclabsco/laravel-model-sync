package gen_test

import (
	"testing"

	"github.com/hclabsco/laravel-model-sync/go/compare"
	"github.com/hclabsco/laravel-model-sync/go/internal/gen"
)

// The expected Go types come from the column table in Laravel Go's schema.md:
// Decimal reads into numeric.Decimal, Date into date.Date, Time into string,
// IPAddress into netip.Addr, and UUID into the standard library's uuid.UUID.
func TestFieldForUsesTheFrameworksTypes(t *testing.T) {
	for _, tc := range []struct {
		dataType, typ, imp string
	}{
		{"numeric", "numeric.Decimal", "go.laravel.com/numeric"},
		{"date", "date.Date", "go.laravel.com/date"},
		{"time without time zone", "string", ""},
		{"time with time zone", "string", ""},
		{"inet", "netip.Addr", "net/netip"},
		{"uuid", "uuid.UUID", "uuid"},
		{"timestamp with time zone", "time.Time", "time"},
		{"macaddr", "string", ""},
		{"cidr", "string", ""},
		// db.JSON[any] reads a JSON object and a JSON array, such as the
		// '[]' default in schema.md; db.JSON[map[string]any] fails on arrays.
		{"jsonb", "db.JSON[any]", "go.laravel.com/db"},
	} {
		f, ok := gen.FieldFor(compare.Column{Name: "x", DataType: tc.dataType})
		if !ok {
			t.Errorf("%s: no field", tc.dataType)
			continue
		}
		if f.Type != tc.typ || f.Import != tc.imp {
			t.Errorf("%s: got %s (import %q), want %s (import %q)", tc.dataType, f.Type, f.Import, tc.typ, tc.imp)
		}
	}
}

// The skeleton's User hides password and remember_token from JSON, so a
// generated model does the same.
func TestFieldForHidesSecretsFromJSON(t *testing.T) {
	for _, name := range []string{"password", "remember_token"} {
		f, _ := gen.FieldFor(compare.Column{Name: name, DataType: "character varying"})
		if want := "json:\"-\""; f.Tag != want {
			t.Errorf("%s: tag %s, want %s", name, f.Tag, want)
		}
	}
}

// PostgreSQL reports a pgvector column as USER-DEFINED with udt_name vector.
// schema.md maps Vector to db.Vector, which scans NULL as a nil Vector, and
// queries.md keeps the embedding out of JSON.
func TestFieldForReadsAVectorIntoDBVector(t *testing.T) {
	f, ok := gen.FieldFor(compare.Column{Name: "embedding", DataType: "USER-DEFINED", UDTName: "vector", Nullable: true})
	if !ok {
		t.Fatal("no field for a vector column")
	}
	if f.Type != "db.Vector" || f.Import != "go.laravel.com/db" || f.Tag != `json:"-"` {
		t.Errorf("got %s %s (import %q), want db.Vector json:\"-\" (import go.laravel.com/db)", f.Type, f.Tag, f.Import)
	}
}

func TestFieldForReadsCitextIntoString(t *testing.T) {
	f, _ := gen.FieldFor(compare.Column{Name: "email", DataType: "USER-DEFINED", UDTName: "citext", Nullable: true})
	if f.Type != "*string" {
		t.Errorf("got %s, want *string", f.Type)
	}
}
