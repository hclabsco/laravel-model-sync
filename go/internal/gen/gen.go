// Package gen writes Go struct fields for table columns, in the shape Laravel
// Go's docs give models.
package gen

import (
	"strings"

	"go.laravel.com/db"

	"github.com/hclabsco/laravel-model-sync/go/compare"
)

// Field is a struct field to write for one column.
type Field struct {
	Name   string
	Type   string
	Tag    string
	Import string
}

// Line renders the field as one line of a struct body.
func (f Field) Line() string {
	return f.Name + " " + f.Type + " `" + f.Tag + "`"
}

type goType struct {
	name, imp string
}

// types follows the column table in Laravel Go's schema.md.
var types = map[string]goType{
	"smallint": {"int64", ""}, "integer": {"int64", ""}, "bigint": {"int64", ""},
	"text": {"string", ""}, "character varying": {"string", ""}, "character": {"string", ""},
	"USER-DEFINED": {"string", ""}, "macaddr": {"string", ""}, "cidr": {"string", ""},
	"time without time zone": {"string", ""}, "time with time zone": {"string", ""},
	"boolean": {"bool", ""},
	"real":    {"float64", ""}, "double precision": {"float64", ""},
	"numeric":                     {"numeric.Decimal", "go.laravel.com/numeric"},
	"timestamp without time zone": {"time.Time", "time"}, "timestamp with time zone": {"time.Time", "time"},
	"date":  {"date.Date", "go.laravel.com/date"},
	"inet":  {"netip.Addr", "net/netip"},
	"bytea": {"[]byte", ""},
	"uuid":  {"uuid.UUID", "uuid"},
	// db.JSON[any] reads both a JSON object and a JSON array.
	"json": {"db.JSON[any]", "go.laravel.com/db"}, "jsonb": {"db.JSON[any]", "go.laravel.com/db"},
}

// FieldFor returns the field for column c, or false when the column's type has
// no mapping and the field must be written by hand.
func FieldFor(c compare.Column) (Field, bool) {
	if c.DataType == "USER-DEFINED" && c.UDTName == "vector" {
		return vectorField(c), true
	}
	t, ok := types[c.DataType]
	if !ok {
		return Field{}, false
	}

	name := GoName(c.Name)
	typ := t.name
	frameworkTimestamp := t.name == "time.Time" && (c.Name == "created_at" || c.Name == "updated_at")
	if c.Nullable && !frameworkTimestamp && t.name != "[]byte" {
		typ = "*" + typ
	}

	var dbTag []string
	if db.ColumnName(name) != c.Name {
		dbTag = append(dbTag, c.Name)
	}
	if c.HasDefault && c.Name != "id" {
		if len(dbTag) == 0 {
			dbTag = append(dbTag, "")
		}
		dbTag = append(dbTag, "default")
	}
	tag := `json:"` + c.Name + `"`
	if hiddenFromJSON[c.Name] {
		tag = `json:"-"`
	}
	if len(dbTag) > 0 {
		tag += ` db:"` + strings.Join(dbTag, ",") + `"`
	}

	return Field{Name: name, Type: typ, Tag: tag, Import: t.imp}, true
}

// vectorField reads a pgvector column into db.Vector, as schema.md maps it.
// db.Vector scans NULL as a nil Vector, so it needs no pointer, and like the
// Document in queries.md it stays out of JSON responses.
func vectorField(c compare.Column) Field {
	name := GoName(c.Name)
	tag := `json:"-"`
	if db.ColumnName(name) != c.Name {
		tag += ` db:"` + c.Name + `"`
	}

	return Field{Name: name, Type: "db.Vector", Tag: tag, Import: "go.laravel.com/db"}
}

// hiddenFromJSON are columns the skeleton's User keeps out of JSON responses.
var hiddenFromJSON = map[string]bool{"password": true, "remember_token": true}

// initialisms are the words Go writes in capitals (Go Code Review Comments).
var initialisms = map[string]bool{
	"id": true, "url": true, "uri": true, "api": true, "uuid": true, "ulid": true,
	"ip": true, "http": true, "https": true, "json": true, "sql": true, "html": true,
	"sku": true, "vat": true, "otp": true, "sms": true, "ui": true, "os": true,
}

// GoName converts a snake_case column name to a Go field name.
func GoName(column string) string {
	var b strings.Builder
	for _, word := range strings.Split(column, "_") {
		if word == "" {
			continue
		}
		if initialisms[word] {
			b.WriteString(strings.ToUpper(word))
			continue
		}
		b.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}

	return b.String()
}
