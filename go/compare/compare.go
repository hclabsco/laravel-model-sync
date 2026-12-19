// Package compare checks Laravel Go models against the columns of the tables
// they read, and reports every place where the two disagree.
package compare

// Model is a struct the framework reads from one table.
type Model struct {
	Name   string  `json:"name"`
	Table  string  `json:"table"`
	File   string  `json:"file,omitempty"`
	Line   int     `json:"line,omitempty"`
	Fields []Field `json:"fields"`
	// SearchEmbedding is set when the model defines SearchEmbeddingDimensions:
	// the database search engine then writes and reads its embedding column.
	SearchEmbedding bool `json:"search_embedding,omitempty"`
	// PreviewCandidate marks a plain JSON struct used as a db:"-" field.
	// The CLI can disambiguate it once it knows which tables exist.
	PreviewCandidate bool `json:"-"`
}

// searchEmbeddingColumn is the column the database search engine stores a
// model's embedding in (search.EmbeddingColumn).
const searchEmbeddingColumn = "embedding"

// Field is one struct field that maps to a column.
type Field struct {
	Name    string `json:"name"`
	Column  string `json:"column"`
	Type    string `json:"type"`
	Pointer bool   `json:"pointer"`
	Default bool   `json:"default"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
}

// Column is a table column as the database reports it.
type Column struct {
	Name       string `json:"name"`
	DataType   string `json:"data_type"`
	Nullable   bool   `json:"nullable"`
	HasDefault bool   `json:"has_default"`
	Generated  bool   `json:"generated"`
	// UDTName names a USER-DEFINED type, such as vector or citext.
	UDTName string `json:"udt_name,omitempty"`
}

// typeName is the column type as a migration names it.
func (c Column) typeName() string {
	if c.DataType == "USER-DEFINED" && c.UDTName != "" {
		return c.UDTName
	}

	return c.DataType
}

// Drift is one disagreement between a model and its table.
type Drift struct {
	Level   string `json:"level"`
	Kind    string `json:"kind"`
	Model   string `json:"model"`
	Table   string `json:"table"`
	Field   string `json:"field,omitempty"`
	Column  string `json:"column,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message,omitempty"`
}

// Drift levels. An error is a mistake the framework fails on at run time; a
// warning is code that runs but probably does not do what was meant.
const (
	LevelError = "error"
	LevelWarn  = "warn"
)

// Drift kinds.
const (
	KindMissingTable           = "missing_table"
	KindMissingColumn          = "missing_column"
	KindNullableNotPointer     = "nullable_not_pointer"
	KindTypeMismatch           = "type_mismatch"
	KindUnknownType            = "unknown_type"
	KindDefaultWithoutDefault  = "default_tag_without_db_default"
	KindRequiredColumnNoField  = "required_column_missing_field"
	KindUnmappedOptionalColumn = "unmapped_column"
	KindGeneratedColumnField   = "generated_column_field"
)

// Compare returns the drifts between models and tables, model by model in
// input order. Within a model it reports fields in declaration order, then the
// table's columns that no field reads, in table order.
func Compare(models []Model, tables map[string][]Column) []Drift {
	var drifts []Drift
	for _, m := range models {
		columns, ok := tables[m.Table]
		if !ok {
			drifts = append(drifts, newDrift(LevelError, KindMissingTable, m, Field{}, "",
				"model "+m.Name+" reads table "+m.Table+", which does not exist"))
			continue
		}
		drifts = append(drifts, compareModel(m, columns)...)
	}

	return drifts
}

func compareModel(m Model, columns []Column) []Drift {
	var drifts []Drift
	byName := make(map[string]Column, len(columns))
	for _, c := range columns {
		byName[c.Name] = c
	}

	mapped := make(map[string]bool, len(m.Fields))
	for _, f := range m.Fields {
		mapped[f.Column] = true
		c, ok := byName[f.Column]
		if !ok {
			drifts = append(drifts, newDrift(LevelError, KindMissingColumn, m, f, f.Column,
				m.Name+"."+f.Name+" reads column "+m.Table+"."+f.Column+", which does not exist"))
			continue
		}
		drifts = append(drifts, compareField(m, f, c)...)
	}

	for _, c := range columns {
		// The database computes a generated column, so a model leaves it out.
		if mapped[c.Name] || c.Generated {
			continue
		}
		if !c.Nullable && !c.HasDefault {
			drifts = append(drifts, newDrift(LevelError, KindRequiredColumnNoField, m, Field{}, c.Name,
				"column "+m.Table+"."+c.Name+" is NOT NULL with no default, and "+m.Name+" has no field for it, so creating a "+m.Name+" fails"))
			continue
		}
		if m.SearchEmbedding && c.Name == searchEmbeddingColumn {
			continue
		}
		drifts = append(drifts, newDrift(LevelWarn, KindUnmappedOptionalColumn, m, Field{}, c.Name,
			"column "+m.Table+"."+c.Name+" has no field on "+m.Name+", so its value is never read"))
	}

	return drifts
}

func known(goType string) bool {
	_, ok := accepts[goType]

	return ok
}

func compareField(m Model, f Field, c Column) []Drift {
	var drifts []Drift
	// A nil []byte or db.Vector reads and writes NULL, and a type the check
	// cannot map may be a sql.Scanner such as sql.NullString, so none of them
	// needs a pointer.
	if c.Nullable && !f.Pointer && !filledByFramework(f) && f.Type != TypeBytes && f.Type != TypeVector && known(f.Type) {
		drifts = append(drifts, newDrift(LevelError, KindNullableNotPointer, m, f, c.Name,
			m.Name+"."+f.Name+" is "+f.Type+" but column "+m.Table+"."+c.Name+" is nullable: make it a pointer, or the column NOT NULL"))
	}

	switch accepted, known := compatible(f.Type, c); {
	case !known:
		drifts = append(drifts, newDrift(LevelWarn, KindUnknownType, m, f, c.Name,
			m.Name+"."+f.Name+" has a type the check cannot map, so column "+m.Table+"."+c.Name+" ("+c.typeName()+") is not checked"))
	case !accepted:
		drifts = append(drifts, newDrift(LevelError, KindTypeMismatch, m, f, c.Name,
			m.Name+"."+f.Name+" is "+f.Type+" but column "+m.Table+"."+c.Name+" is "+c.typeName()))
	}

	if c.Generated {
		drifts = append(drifts, newDrift(LevelWarn, KindGeneratedColumnField, m, f, c.Name,
			m.Name+"."+f.Name+" reads generated column "+m.Table+"."+c.Name+", which the database computes, so model.Save fails when it writes the field"))
	}

	if f.Default && !c.HasDefault {
		drifts = append(drifts, newDrift(LevelWarn, KindDefaultWithoutDefault, m, f, c.Name,
			m.Name+"."+f.Name+` is tagged db:",default" but column `+m.Table+"."+c.Name+" has no default, so a zero value is written"))
	}

	return drifts
}

// filledByFramework reports the timestamps that table.Timestamps() creates as
// nullable but the framework sets on every create and update, so the docs
// declare them as time.Time.
func filledByFramework(f Field) bool {
	return f.Type == TypeTime && (f.Column == "created_at" || f.Column == "updated_at")
}

func newDrift(level, kind string, m Model, f Field, column, message string) Drift {
	file, line := m.File, m.Line
	if f.File != "" {
		file, line = f.File, f.Line
	}

	return Drift{
		Level: level, Kind: kind, Model: m.Name, Table: m.Table,
		Field: f.Name, Column: column, File: file, Line: line, Message: message,
	}
}
