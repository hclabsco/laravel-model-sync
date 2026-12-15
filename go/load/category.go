package load

import (
	"go/token"
	"go/types"
	"sort"

	"github.com/hclabsco/laravel-model-sync/go/compare"
)

// category maps a field's Go type to the type category compare checks, and
// reports whether the field is a pointer (a nullable column).
func category(t types.Type) (string, bool) {
	pointer := false
	if p, ok := t.(*types.Pointer); ok {
		t, pointer = p.Elem(), true
	}

	switch {
	case isTime(t):
		return compare.TypeTime, pointer
	case isNamed(t, "uuid", "UUID"), isNamed(t, "github.com/google/uuid", "UUID"):
		return compare.TypeUUID, pointer
	case isNamed(t, "go.laravel.com/numeric", "Decimal"):
		return compare.TypeDecimal, pointer
	case isNamed(t, "go.laravel.com/date", "Date"):
		return compare.TypeDate, pointer
	case isNamed(t, "net/netip", "Addr"):
		return compare.TypeIP, pointer
	case isNamed(t, "go.laravel.com/db", "Vector"):
		return compare.TypeVector, pointer
	case isNamed(t, "go.laravel.com/db", "JSON"):
		return compare.TypeJSON, pointer
	case isNamed(t, "go.laravel.com/crypt", "Encrypted"):
		return compare.TypeEncrypted, pointer
	}

	if s, ok := t.Underlying().(*types.Slice); ok {
		if b, ok := s.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
			return compare.TypeBytes, pointer
		}
	}

	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return compare.TypeUnknown, pointer
	}
	switch info := b.Info(); {
	case info&types.IsInteger != 0:
		return compare.TypeInt, pointer
	case info&types.IsFloat != 0:
		return compare.TypeFloat, pointer
	case info&types.IsString != 0:
		return compare.TypeString, pointer
	case info&types.IsBoolean != 0:
		return compare.TypeBool, pointer
	}

	return compare.TypeUnknown, pointer
}

func isTime(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}

	return isNamed(t, "time", "Time")
}

func isNamed(t types.Type, pkgPath, name string) bool {
	n, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := n.Obj()

	return obj.Pkg() != nil && obj.Pkg().Path() == pkgPath && obj.Name() == name
}

func slicesSortByPos(objs []types.Object, fset *token.FileSet) {
	sort.SliceStable(objs, func(i, j int) bool {
		a, b := fset.Position(objs[i].Pos()), fset.Position(objs[j].Pos())
		if a.Filename != b.Filename {
			return a.Filename < b.Filename
		}

		return a.Offset < b.Offset
	})
}
