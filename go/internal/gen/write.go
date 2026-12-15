package gen

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/str"
	"golang.org/x/tools/go/ast/astutil"

	"github.com/hclabsco/laravel-model-sync/go/compare"
)

// NewModel returns the name and source of a model file for table, and the
// columns it could not map.
func NewModel(pkg, table string, columns []compare.Column) (name string, src []byte, skipped []compare.Column, err error) {
	name = str.Studly(str.Singular(table))
	fields, skipped := fieldsFor(columns)

	var b bytes.Buffer
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	for _, imp := range imports(fields) {
		fmt.Fprintf(&b, "import %q\n", imp)
	}
	fmt.Fprintf(&b, "\ntype %s struct {\n", name)
	for _, f := range fields {
		b.WriteString("\t" + f.Line() + "\n")
	}
	b.WriteString("}\n")
	if db.TableName(name) != table {
		fmt.Fprintf(&b, "\nfunc (%s) TableName() string { return %q }\n", name, table)
	}

	src, err = tidy(b.Bytes())

	return name, src, skipped, err
}

// Taken is a column whose field name the struct already uses, for example
// for a db:"-" field or a relationship.
type Taken struct {
	Column compare.Column
	Field  string
}

// AddFields inserts fields for columns at the end of struct model in the file
// at path, adds the imports they need, and formats the file with gofmt. It
// returns the names of the fields it added, the columns with no Go type, and
// the columns whose field name the struct already uses.
func AddFields(path, model string, columns []compare.Column) (added []string, skipped []compare.Column, taken []Taken, err error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, err
	}
	end, existing, err := structEnd(src, model)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%s: %w", path, err)
	}

	all, skipped := fieldsFor(columns)
	var fields []Field
	for i, f := range all {
		if existing[f.Name] {
			taken = append(taken, Taken{Column: columnFor(columns, all[i]), Field: f.Name})
			continue
		}
		fields = append(fields, f)
	}
	if len(fields) == 0 {
		return nil, skipped, taken, nil
	}

	var insert strings.Builder
	for _, f := range fields {
		insert.WriteString("\t" + f.Line() + "\n")
		added = append(added, f.Name)
	}
	out := slices.Concat(src[:end], []byte(insert.String()), src[end:])

	out, err = withImports(out, imports(fields))
	if err != nil {
		return nil, nil, nil, err
	}

	return added, skipped, taken, os.WriteFile(path, out, 0o644)
}

// columnFor returns the column a field was made for.
func columnFor(columns []compare.Column, f Field) compare.Column {
	for _, c := range columns {
		if GoName(c.Name) == f.Name {
			return c
		}
	}

	return compare.Column{}
}

// structEnd returns the offset of the closing brace of struct name, at the
// start of its line, and the names of the struct's fields.
func structEnd(src []byte, name string) (int, map[string]bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return 0, nil, err
	}
	var st *ast.StructType
	ast.Inspect(file, func(n ast.Node) bool {
		if ts, ok := n.(*ast.TypeSpec); ok && ts.Name.Name == name {
			st, _ = ts.Type.(*ast.StructType)
			return false
		}
		return st == nil
	})
	if st == nil {
		return 0, nil, fmt.Errorf("no struct %s", name)
	}
	names := map[string]bool{}
	for _, f := range st.Fields.List {
		for _, n := range f.Names {
			names[n.Name] = true
		}
		if len(f.Names) == 0 {
			names[embeddedName(f.Type)] = true
		}
	}
	end := fset.Position(st.Fields.Closing).Offset

	return bytes.LastIndexByte(src[:end], '\n') + 1, names, nil
}

// embeddedName returns the field name of an embedded type: its type name.
func embeddedName(t ast.Expr) string {
	switch t := t.(type) {
	case *ast.StarExpr:
		return embeddedName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return embeddedName(t.X)
	}

	return ""
}

func withImports(src []byte, paths []string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		astutil.AddImport(fset, file, p)
	}
	var b bytes.Buffer
	if err := format.Node(&b, fset, file); err != nil {
		return nil, err
	}

	return b.Bytes(), nil
}

func fieldsFor(columns []compare.Column) ([]Field, []compare.Column) {
	var fields []Field
	var skipped []compare.Column
	for _, c := range columns {
		if f, ok := FieldFor(c); ok {
			fields = append(fields, f)
			continue
		}
		skipped = append(skipped, c)
	}

	return fields, skipped
}

func imports(fields []Field) []string {
	var out []string
	for _, f := range fields {
		if f.Import != "" && !slices.Contains(out, f.Import) {
			out = append(out, f.Import)
		}
	}

	return out
}

// tidy groups the imports and formats the file as gofmt would.
func tidy(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, imp := range file.Imports {
		paths = append(paths, strings.Trim(imp.Path.Value, `"`))
	}
	for _, p := range paths {
		astutil.DeleteImport(fset, file, p)
	}
	std, other := []string{}, []string{}
	for _, p := range paths {
		if strings.Contains(strings.SplitN(p, "/", 2)[0], ".") {
			other = append(other, p)
		} else {
			std = append(std, p)
		}
	}
	var b bytes.Buffer
	if err := format.Node(&b, fset, file); err != nil {
		return nil, err
	}
	body := b.String()
	if len(paths) == 0 {
		return []byte(body), nil
	}

	header, rest, _ := strings.Cut(body, "\n")
	var imp strings.Builder
	imp.WriteString("\nimport (\n")
	for _, p := range std {
		fmt.Fprintf(&imp, "\t%q\n", p)
	}
	if len(std) > 0 && len(other) > 0 {
		imp.WriteString("\n")
	}
	for _, p := range other {
		fmt.Fprintf(&imp, "\t%q\n", p)
	}
	imp.WriteString(")\n")

	return format.Source([]byte(header + "\n" + imp.String() + rest))
}
