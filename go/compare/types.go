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
	TypeDecimal   = "decimal"
	TypeDate      = "date"
	TypeIP        = "ip"
	TypeVector    = "vector"
	TypeUnknown   = "unknown"
)

// accepts lists the PostgreSQL data types (information_schema.columns.data_type)
// that each Go type category reads and writes without a conversion error. The
// column-to-type table in Laravel Go's schema.md is the source: time-of-day
// columns read into string, and JSON into db.JSON, string or []byte.
var accepts = map[string][]string{
	TypeInt: {"smallint", "integer", "bigint"},
	TypeString: {
		"text", "character varying", "character", "citext", "uuid", "USER-DEFINED", "inet", "cidr", "macaddr",
		"time without time zone", "time with time zone", "json", "jsonb",
		"ARRAY", "interval", "money", "tsvector",
	},
	TypeBool:  {"boolean"},
	TypeFloat: {"real", "double precision", "numeric"},
	// schema.md reads Time and TimeTZ columns into string, not time.Time.
	TypeTime:      {"timestamp without time zone", "timestamp with time zone", "date"},
	TypeBytes:     {"bytea", "json", "jsonb"},
	TypeUUID:      {"uuid"},
	TypeJSON:      {"json", "jsonb"},
	TypeEncrypted: {"text", "character varying"},
	TypeDecimal:   {"numeric"},
	TypeDate:      {"date"},
	TypeIP:        {"inet"},
	// pgvector's vector type is an extension type, so information_schema
	// reports it as USER-DEFINED.
	TypeVector: {"USER-DEFINED"},
}

// compatible reports whether a field of category goType can hold a column of
// dataType, and whether the category is known at all.
func compatible(goType string, c Column) (accepted, known bool) {
	types, ok := accepts[goType]
	if !ok {
		return false, false
	}
	// db.Vector reads only pgvector's vector among the USER-DEFINED types.
	if goType == TypeVector && c.UDTName != "" && c.UDTName != "vector" {
		return false, true
	}

	return slices.Contains(types, c.DataType), true
}
