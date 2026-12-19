// Package load reads the model structs of a Laravel Go application from its
// source, with the table and column names the framework gives them.
package load

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"strings"
	"sync"

	"go.laravel.com/db"
	"golang.org/x/tools/go/packages"

	"github.com/hclabsco/laravel-model-sync/go/compare"
)

// Models loads the models package at pattern (for example "./models"),
// resolved from the module directory dir. A model is an exported struct with
// an ID field, or with a TableName method, as the framework's docs define one.
func Models(dir, pattern string) ([]compare.Model, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo,
		Dir:  dir,
	}
	pkgs, err := packages.Load(cfg, pattern)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", pattern, err)
	}
	var problems []string
	packages.Visit(pkgs, nil, func(pkg *packages.Package) {
		for _, e := range pkg.Errors {
			problems = append(problems, e.Error())
		}
	})
	// The go command and the type checker report the same error, so the
	// first one is enough.
	switch len(problems) {
	case 0:
	case 1:
		return nil, fmt.Errorf("load %s: %s", pattern, problems[0])
	default:
		return nil, fmt.Errorf("load %s: %s (and %d more)", pattern, problems[0], len(problems)-1)
	}

	previews := sync.OnceValue(func() map[string]bool { return modulePreviews(cfg) })
	var models []compare.Model
	for _, pkg := range pkgs {
		l := loader{fset: pkg.Fset, info: pkg.TypesInfo, files: pkg.Syntax}
		models = append(models, l.models(pkg.Types, previews)...)
	}

	return models, nil
}

type loader struct {
	fset  *token.FileSet
	info  *types.Info
	files []*ast.File
}

func (l loader) models(pkg *types.Package, previews func() map[string]bool) []compare.Model {
	var out []compare.Model
	decls := declarationOrder(pkg, l.fset)
	ignored := make(map[string]bool)
	recordFields(ignored, decls)
	for _, obj := range decls {
		named, ok := obj.Type().(*types.Named)
		if !ok || !obj.Exported() {
			continue
		}
		st, ok := named.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		// A struct with a model:"join" field reads the model it embeds
		// through a pivot table (model-relationships.md, join-row models),
		// so it is not a model of its own.
		if holdsJoinRow(st) {
			continue
		}
		table, hasTableName := l.tableName(named)
		if !hasTableName && !hasField(st, "ID") {
			continue
		}
		if table == "" {
			table = db.TableName(obj.Name())
		}
		pos := l.fset.Position(obj.Pos())
		out = append(out, compare.Model{
			Name: obj.Name(), Table: table, File: pos.Filename, Line: pos.Line,
			Fields:           l.fields(st, 0),
			SearchEmbedding:  searchedByMeaning(named),
			PreviewCandidate: ignored[named.String()] && plainJSONStruct(named, st) && previews()[named.String()],
		})
	}

	return out
}

// declarationOrder returns the package's type names in the order they appear
// in the source, so reports follow the code.
func declarationOrder(pkg *types.Package, fset *token.FileSet) []types.Object {
	scope := pkg.Scope()
	objs := make([]types.Object, 0, scope.Len())
	for _, name := range scope.Names() {
		if tn, ok := scope.Lookup(name).(*types.TypeName); ok {
			objs = append(objs, tn)
		}
	}
	slicesSortByPos(objs, fset)

	return objs
}

// tableName returns the constant a TableName() string method returns. The
// method exists but returns no constant: the table is unknown, so the name is
// left empty and the caller falls back to the framework's convention.
func (l loader) tableName(named *types.Named) (string, bool) {
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, named.Obj().Pkg(), "TableName")
	fn, ok := obj.(*types.Func)
	if !ok {
		return "", false
	}
	for _, file := range l.files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || l.info.Defs[fd.Name] != fn || fd.Body == nil || len(fd.Body.List) != 1 {
				continue
			}
			ret, ok := fd.Body.List[0].(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				continue
			}
			if tv := l.info.Types[ret.Results[0]]; tv.Value != nil && tv.Value.Kind() == constant.String {
				return constant.StringVal(tv.Value), true
			}
		}
	}

	return "", true
}

// searchedByMeaning reports a SearchEmbeddingDimensions() int method, which
// makes a model searchable by meaning (search.md).
func searchedByMeaning(named *types.Named) bool {
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, named.Obj().Pkg(), "SearchEmbeddingDimensions")
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	sig := fn.Signature()
	if sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return false
	}
	basic, ok := sig.Results().At(0).Type().(*types.Basic)

	return ok && basic.Kind() == types.Int
}

func holdsJoinRow(st *types.Struct) bool {
	for i := range st.NumFields() {
		if reflect.StructTag(st.Tag(i)).Get("model") == "join" {
			return true
		}
	}

	return false
}

func hasField(st *types.Struct, name string) bool {
	for i := range st.NumFields() {
		f := st.Field(i)
		if f.Name() == name {
			return true
		}
		if f.Embedded() {
			if inner, ok := derefStruct(f.Type()); ok && hasField(inner, name) {
				return true
			}
		}
	}

	return false
}

type rankedField struct {
	compare.Field
	depth int
}

// fields mirrors db.Fields in go.laravel.com: the same skip, embed and
// shadowing rules, with db.ColumnName for the names.
func (l loader) fields(st *types.Struct, depth int) []compare.Field {
	ranked := l.collect(st, depth)
	kept := make([]compare.Field, 0, len(ranked))
	depths := make([]int, 0, len(ranked))
	at := make(map[string]int, len(ranked))
	for _, rf := range ranked {
		if i, ok := at[rf.Column]; ok {
			if rf.depth < depths[i] {
				kept[i], depths[i] = rf.Field, rf.depth
			}
			continue
		}
		at[rf.Column] = len(kept)
		kept = append(kept, rf.Field)
		depths = append(depths, rf.depth)
	}

	return kept
}

func (l loader) collect(st *types.Struct, depth int) []rankedField {
	var out []rankedField
	for i := range st.NumFields() {
		f := st.Field(i)
		tag := reflect.StructTag(st.Tag(i))
		name, options, _ := strings.Cut(tag.Get("db"), ",")
		if _, relationship := tag.Lookup("model"); name == "-" || relationship {
			continue
		}
		if f.Embedded() && name == "" {
			_, isPtr := f.Type().(*types.Pointer)
			if inner, ok := derefStruct(f.Type()); ok && !isTime(f.Type()) && (f.Exported() || !isPtr) {
				out = append(out, l.collect(inner, depth+1)...)
				continue
			}
		}
		if !f.Exported() {
			continue
		}
		column := name
		if column == "" {
			column = db.ColumnName(f.Name())
		}
		if hasOption(options, "embed") {
			if inner, ok := f.Type().Underlying().(*types.Struct); ok {
				for _, in := range l.fields(inner, depth) {
					in.Column = column + "_" + in.Column
					out = append(out, rankedField{Field: in, depth: depth})
				}
			}
			continue
		}
		pos := l.fset.Position(f.Pos())
		typ, pointer := category(f.Type())
		out = append(out, rankedField{depth: depth, Field: compare.Field{
			Name: f.Name(), Column: column, Type: typ, Pointer: pointer,
			Default: hasOption(options, "default"), File: pos.Filename, Line: pos.Line,
		}})
	}

	return out
}

func hasOption(options, want string) bool {
	for _, o := range strings.Split(options, ",") {
		if o == want {
			return true
		}
	}

	return false
}

func derefStruct(t types.Type) (*types.Struct, bool) {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	st, ok := t.Underlying().(*types.Struct)

	return st, ok
}
