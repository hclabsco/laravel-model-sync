package compare

import "slices"

// Go type categories that a loader assigns to fields.
const (
	TypeInt       = "int"
	TypeString    = "string"
	TypeBool      = "bool"
	TypeFloat     = "float"
	TypeTime      = "time"
	TypeBytes     = "bytes"
	TypeUUID      = "uuid"
	TypeJSON      = "json"
	TypeEncrypted = "encrypted"
	TypeUnknown   = "unknown"
)

// accepts lists the PostgreSQL data types (information_schema.columns.data_type)
// that each Go type category reads and writes without a conversion error.
var accepts = map[string][]string{
	TypeInt:    {"smallint", "integer", "bigint"},
	TypeString: {"text", "character varying", "character", "citext", "uuid", "USER-DEFINED", "inet", "cidr", "macaddr"},
	TypeBool:   {"boolean"},
	TypeFloat:  {"real", "double precision", "numeric"},
	TypeTime: {
		"timestamp without time zone", "timestamp with time zone", "date",
		"time without time zone", "time with time zone",
	},
	TypeBytes:     {"bytea"},
	TypeUUID:      {"uuid"},
	TypeJSON:      {"json", "jsonb"},
	TypeEncrypted: {"text", "character varying"},
}

// compatible reports whether a field of category goType can hold a column of
// dataType, and whether the category is known at all.
func compatible(goType, dataType string) (accepted, known bool) {
	types, ok := accepts[goType]
	if !ok {
		return false, false
	}

	return slices.Contains(types, dataType), true
}
