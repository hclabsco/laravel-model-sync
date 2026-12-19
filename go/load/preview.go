package load

import (
	"go/ast"
	"go/types"
	"reflect"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

// A db:"-" field can carry a response assembled in memory. A reference
// through a mapped field or relationship overrides that hint.
func recordFields(ignored map[string]bool, decls []types.Object) {
	for _, obj := range decls {
		st, ok := obj.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := range st.NumFields() {
			t := referencedType(st.Field(i).Type())
			if t == nil || t == types.Unalias(obj.Type()) {
				continue
			}
			tag := reflect.StructTag(st.Tag(i))
			if tag.Get("db") != "-" || tag.Get("model") != "" {
				ignored[t.String()] = false
			} else if _, seen := ignored[t.String()]; !seen {
				ignored[t.String()] = true
			}
		}
	}
}

// A handler may query a type that the models package only uses in a
// db:"-" field. Only skip it if the whole application can be inspected.
// The two package loads have different type identities, so match by path
// and name. Keep generic arguments (including wrappers) and reflected
// types even when they are passed to the model API indirectly.
func modulePreviews(cfg *packages.Config) map[string]bool {
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil
	}
	previews := make(map[string]bool)
	for _, pkg := range pkgs {
		if pkg.IllTyped || len(pkg.Errors) != 0 || pkg.TypesInfo == nil {
			return nil
		}
		recordFields(previews, declarationOrder(pkg.Types, pkg.Fset))
		for _, inst := range pkg.TypesInfo.Instances {
			for i := range inst.TypeArgs.Len() {
				if t := referencedType(inst.TypeArgs.At(i)); t != nil {
					previews[t.String()] = false
				}
			}
		}
		for expr := range pkg.TypesInfo.Types {
			call, ok := expr.(*ast.CallExpr)
			if !ok {
				continue
			}
			fn := typeutil.StaticCallee(pkg.TypesInfo, call)
			if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "reflect" {
				continue
			}
			for _, arg := range call.Args {
				if t := referencedType(pkg.TypesInfo.TypeOf(arg)); t != nil {
					previews[t.String()] = false
				}
			}
		}
	}
	return previews
}

// Unwrap named collections and pointers, preserving the model's identity.
func referencedType(t types.Type) *types.Named {
	if t == nil {
		return nil
	}
	if s, ok := t.Underlying().(*types.Slice); ok {
		t = s.Elem()
	}
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	named, _ := types.Unalias(t).(*types.Named)
	return named
}

func plainJSONStruct(named *types.Named, st *types.Struct) bool {
	if named.NumMethods() != 0 {
		return false
	}
	for i := range st.NumFields() {
		tag := reflect.StructTag(st.Tag(i))
		if st.Field(i).Embedded() || tag.Get("json") == "" || tag.Get("db") != "" || tag.Get("model") != "" {
			return false
		}
	}
	return true
}
