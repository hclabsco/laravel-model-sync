package load

import (
	"go/types"
	"reflect"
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
	return ignored
}

// Resolve aliases at each layer so []*Alias and *Model share a key.
func referencedType(t types.Type) *types.Named {
	t = types.Unalias(t)
	if s, ok := t.(*types.Slice); ok {
		t = types.Unalias(s.Elem())
	}
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	named, _ := t.(*types.Named)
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
