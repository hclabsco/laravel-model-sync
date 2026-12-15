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

// AddFields inserts fields for columns at the end of struct model in the file
// at path, adds the imports they need, and leaves the rest of the file as it
// was. It returns the names of the fields it added.
func AddFields(path, model string, columns []compare.Column) (added []string, skipped []compare.Column, err error) {
	fields, skipped := fieldsFor(columns)
	if len(fields) == 0 {
		return nil, skipped, nil
	}

	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	end, err := structEnd(src, model)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}

	var insert strings.Builder
	for _, f := range fields {
		insert.WriteString("\t" + f.Line() + "\n")
		added = append(added, f.Name)
	}
	out := slices.Concat(src[:end], []byte(insert.String()), src[end:])

	out, err = withImports(out, imports(fields))
	if err != nil {
		return nil, nil, err
	}

	return added, skipped, os.WriteFile(path, out, 0o644)
}

// structEnd returns the offset of the closing brace of struct name, at the
// start of its line.
func structEnd(src []byte, name string) (int, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return 0, err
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
		return 0, fmt.Errorf("no struct %s", name)
	}
	end := fset.Position(st.Fields.Closing).Offset

	return bytes.LastIndexByte(src[:end], '\n') + 1, nil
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
