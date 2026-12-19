package load

import (
	"go/ast"
	"go/types"
	"reflect"

	"golang.org/x/tools/go/types/typeutil"
)

// A db:"-" field can carry a response assembled in memory. A reference
// through a mapped field or relationship overrides that hint.
func (l loader) ignoredFieldTypes(decls []types.Object) map[*types.Named]bool {
	ignored := make(map[*types.Named]bool)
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
				ignored[t] = false
			} else if _, seen := ignored[t]; !seen {
				ignored[t] = true
			}
		}
	}
	// model.Query[T] and other generic model calls establish that T is
	// persisted even when a response also holds a copy of it.
	for id, inst := range l.info.Instances {
		obj := l.info.Uses[id]
		if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "go.laravel.com/model" {
			continue
		}
		for i := range inst.TypeArgs.Len() {
			delete(ignored, referencedType(inst.TypeArgs.At(i)))
		}
	}
	// FindAll takes a reflect.Type instead of a generic type argument.
	// Look for the model in expressions like TypeFor[T]() and TypeOf(T{}).
	for expr := range l.info.Types {
		call, ok := expr.(*ast.CallExpr)
		if !ok || len(call.Args) != 3 {
			continue
		}
		fn := typeutil.StaticCallee(l.info, call)
		if fn == nil || fn.Name() != "FindAll" || fn.Pkg() == nil || fn.Pkg().Path() != "go.laravel.com/model" {
			continue
		}
		for node := range ast.Preorder(call.Args[1]) {
			if e, ok := node.(ast.Expr); ok {
				delete(ignored, referencedType(l.info.TypeOf(e)))
			}
		}
	}
	return ignored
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
