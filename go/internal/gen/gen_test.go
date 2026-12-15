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
