// Copyright 2026 PolitePixels Limited
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// This project stands against fascism, authoritarianism, and all forms of
// oppression. We built this to empower people, not to enable those who would
// strip others of their rights and dignity.

package goast

import (
	"cmp"
	"go/ast"
	"slices"
	"strconv"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gomodel"
)

const (
	// wordSize is the size and alignment of a pointer in bytes on the 64-bit platforms the
	// field order is chosen for, whatever platform generates the code.
	wordSize = 8

	// unknownAlign places a type that is not known after every type aligned to a word and
	// before the smaller ones, where it adds no padding before them whatever its alignment.
	unknownAlign = wordSize - 1
)

var (
	// scalarNames lists the names of Go's own types that hold no pointer by their size.
	scalarNames = [...]struct {
		names []string
		size  int
	}{
		{names: []string{"bool", "byte", "int8", "uint8"}, size: 1},
		{names: []string{"int16", "uint16"}, size: 2},
		{names: []string{"int32", "uint32", "float32", "rune"}, size: 4},
		{names: []string{"int64", "uint64", "float64", "int", "uint"}, size: wordSize},
	}

	// packageLayouts holds the layout of the types of other packages that generated structs
	// hold most, by the name the code writes them with.
	packageLayouts = map[string]fieldLayout{
		"time.Time": {align: 8, size: 24, pointers: 24}, "time.Duration": {align: 8, size: 8, pointers: 0},
		"uuid.UUID": {align: 1, size: 16, pointers: 0}, "json.RawMessage": sliceLayout, "sql.RawBytes": sliceLayout,
		"netip.Addr": {align: 8, size: 24, pointers: 24}, "netip.Prefix": {align: 8, size: 32, pointers: 24},
		"apd.Decimal": {align: 8, size: 32, pointers: 16}, "decimal.Decimal": {align: 8, size: 16, pointers: 8},
	}

	// sliceLayout is the layout of a slice, whose pointer comes before its length and
	// capacity.
	sliceLayout = fieldLayout{align: wordSize, size: 3 * wordSize, pointers: wordSize}

	// unknownLayout stands for the layout of a type that is not known.
	unknownLayout = fieldLayout{align: unknownAlign, size: 0, pointers: 0}

	// stringLayout is the layout of a string.
	stringLayout = fieldLayout{align: wordSize, size: 2 * wordSize, pointers: wordSize}

	// interfaceLayout is the layout of an interface, which is two pointers.
	interfaceLayout = fieldLayout{align: wordSize, size: 2 * wordSize, pointers: 2 * wordSize}

	// pointerLayout is the layout of a pointer or a map.
	pointerLayout = fieldLayout{align: wordSize, size: wordSize, pointers: wordSize}
)

// fieldLayout is how a field's type lies in memory, in bytes.
type fieldLayout struct {
	// align is the type's alignment.
	align int

	// size is the type's size.
	size int

	// pointers is the length of the start of the type the garbage collector scans, which
	// ends with its last pointer.
	pointers int
}

// scalarLayout returns the layout of a type that holds no pointer and is aligned to its
// size.
//
// Takes size (int) which is the size in bytes.
//
// Returns fieldLayout which is the layout.
func scalarLayout(size int) fieldLayout {
	return fieldLayout{align: size, size: size, pointers: 0}
}

// AlignFields orders a struct's fields so that it usually takes less memory and less of
// it is scanned by the garbage collector.
//
// Fields of a larger alignment come first, and among those the ones that hold pointers,
// the ones ending in fewer bytes without a pointer before the others. Fields that lie the
// same way keep their order. A type of unknown size, such as an embedded struct or a
// named type of another package, comes after the fields aligned to a word. Several such
// fields can leave a struct larger than another order would.
//
// Takes fields ([]*ast.Field) which are the fields, each of one name. AlignFields does
// not change the slice.
//
// Returns []*ast.Field which holds the same fields in their new order.
func AlignFields(fields []*ast.Field) []*ast.Field {
	return slices.SortedStableFunc(slices.Values(fields), func(left, right *ast.Field) int {
		return layoutOf(left.Type).compare(layoutOf(right.Type))
	})
}

// StructDecl declares a struct type of a generated package.
//
// Takes name (string) which names the type.
// Takes fields ([]*ast.Field) which are its fields, in the order the SQL gives them.
// Takes aligned (bool) which orders the fields as AlignFields does.
//
// Returns *ast.GenDecl which is the declaration.
func StructDecl(name string, fields []*ast.Field, aligned bool) *ast.GenDecl {
	if aligned {
		fields = AlignFields(fields)
	}
	return goastutil.GenDeclType(name, goastutil.StructType(fields...))
}

// compare orders two layouts as AlignFields places them.
//
// Takes other (fieldLayout) which is the layout compared with.
//
// Returns int which is negative when the layout comes before other, and positive when it
// comes after.
func (layout fieldLayout) compare(other fieldLayout) int {
	return cmp.Or(
		cmp.Compare(other.align, layout.align),
		cmp.Compare(min(other.pointers, 1), min(layout.pointers, 1)),
		cmp.Compare(layout.withoutPointers(), other.withoutPointers()),
		cmp.Compare(other.size, layout.size),
	)
}

// withoutPointers returns the length of the end of the type that holds no pointer.
//
// Returns int which is the length in bytes, or zero for a type that holds no pointer.
func (layout fieldLayout) withoutPointers() int {
	if layout.pointers == 0 {
		return 0
	}
	return layout.size - layout.pointers
}

// layoutOf returns the layout of a type as generated code writes it.
//
// Takes written (ast.Expr) which is the type's expression.
//
// Returns fieldLayout which is the layout.
func layoutOf(written ast.Expr) fieldLayout {
	switch expression := written.(type) {
	case *ast.StarExpr, *ast.MapType:
		return pointerLayout
	case *ast.ArrayType:
		return arrayLayout(expression)
	case *ast.Ident:
		return namedLayout(expression.Name)
	case *ast.SelectorExpr:
		if qualifier, ok := expression.X.(*ast.Ident); ok {
			return packageLayout(qualifier.Name + "." + expression.Sel.Name)
		}
	case *ast.IndexExpr:
		if holdsNullable(expression.X) {
			return nullableLayout(layoutOf(expression.Index))
		}
	}
	return unknownLayout
}

// arrayLayout returns the layout of a slice, or of an array whose length is written as a
// number.
//
// Takes array (*ast.ArrayType) which is the type's expression.
//
// Returns fieldLayout which is the layout.
func arrayLayout(array *ast.ArrayType) fieldLayout {
	if array.Len == nil {
		return sliceLayout
	}
	literal, isLiteral := array.Len.(*ast.BasicLit)
	element := layoutOf(array.Elt)
	if !isLiteral || element.align == unknownAlign {
		return unknownLayout
	}
	length, err := strconv.Atoi(literal.Value)
	if err != nil || length == 0 {
		return unknownLayout
	}
	pointers := element.pointers
	if pointers > 0 {
		pointers += (length - 1) * element.size
	}
	return fieldLayout{align: element.align, size: length * element.size, pointers: pointers}
}

// namedLayout returns the layout of Go's own types and of those the package declares.
//
// Takes name (string) which is the type's name.
//
// Returns fieldLayout which is the layout.
func namedLayout(name string) fieldLayout {
	switch name {
	case IdentAny, IdentError:
		return interfaceLayout
	case emit.InlineJSONTypeName:
		return sliceLayout
	case IdentString:
		return stringLayout
	default:
		return scalarNamed(name)
	}
}

// scalarNamed looks up the layout of one of Go's own types that hold no pointer.
//
// Takes name (string) which is the type's name.
//
// Returns fieldLayout which is the layout, or unknownLayout for any other name.
func scalarNamed(name string) fieldLayout {
	for _, scalar := range scalarNames {
		if slices.Contains(scalar.names, name) {
			return scalarLayout(scalar.size)
		}
	}
	return unknownLayout
}

// packageLayout looks up the layout of a type of another package.
//
// Takes name (string) which is the type's name as the code writes it.
//
// Returns fieldLayout which is the layout, or unknownLayout when the type is not known.
func packageLayout(name string) fieldLayout {
	if layout, known := packageLayouts[name]; known {
		return layout
	}
	return unknownLayout
}

// holdsNullable reports whether a generic type is the generated Null or sql.Null.
//
// Takes generic (ast.Expr) which is the generic type's expression.
//
// Returns bool which is true for either type.
func holdsNullable(generic ast.Expr) bool {
	if selector, ok := generic.(*ast.SelectorExpr); ok {
		return selector.Sel.Name == gomodel.NullTypeName
	}
	identifier, ok := generic.(*ast.Ident)
	return ok && identifier.Name == gomodel.NullTypeName
}

// nullableLayout returns the layout of a value followed by its Valid flag.
//
// Takes value (fieldLayout) which is the value's layout.
//
// Returns fieldLayout which is the layout of both.
func nullableLayout(value fieldLayout) fieldLayout {
	if value.align == unknownAlign {
		return unknownLayout
	}
	return fieldLayout{align: value.align, size: value.size + value.align, pointers: value.pointers}
}
