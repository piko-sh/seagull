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

package gomodel

// GoCompositeKind says whether a composite Go type is a map, a struct or an instance of a
// generic type.
type GoCompositeKind uint8

const (
	// GoCompositeMap is a map type, map[Key]Value.
	GoCompositeMap GoCompositeKind = iota

	// GoCompositeStruct is an anonymous struct type with Fields.
	GoCompositeStruct

	// GoCompositeInstance is an instance of a generic type, Value[Arguments...], such as
	// opt.Option[uuid.UUID]. Value names the generic type and Arguments its type arguments,
	// in order.
	GoCompositeInstance
)

// NullTypeName names the generic type a generated package declares for a nullable value.
const NullTypeName = "Null"

// GoType identifies a Go type by its import path and name, or describes a map, struct or
// generic instance built from other Go types.
type GoType struct {
	// Composite describes the map, struct or generic instance this Go type is built from, or
	// is nil for a named type. When it is set, Name holds any pointer and slice prefixes
	// wrapping the composite type, or is empty for the type itself, and Package is empty.
	Composite *GoComposite

	// Package is the Go import path (e.g. "github.com/google/uuid"), or empty for built-in
	// types (string, int64, etc.).
	Package string

	// Name is the Go type name (e.g. "Decimal", "string", "*int64").
	Name string
}

// NewGoMap returns the Go map type with the given key and value types.
//
// Takes key (GoType) which is the map's key type.
// Takes value (GoType) which is the map's value type.
//
// Returns GoType which is the map type.
func NewGoMap(key GoType, value GoType) GoType {
	return GoType{
		Composite: &GoComposite{Key: &key, Value: &value, Fields: nil, Arguments: nil, Kind: GoCompositeMap},
		Package:   "",
		Name:      "",
	}
}

// NewGoStruct returns the anonymous Go struct type with the given fields.
//
// Takes fields ([]GoField) which are the struct's fields, in order.
//
// Returns GoType which is the struct type.
func NewGoStruct(fields []GoField) GoType {
	return GoType{
		Composite: &GoComposite{Key: nil, Value: nil, Fields: fields, Arguments: nil, Kind: GoCompositeStruct},
		Package:   "",
		Name:      "",
	}
}

// NullAsPointer converts a generated Null[T] type to *T.
//
// Takes goType (GoType) which is the Go type.
//
// Returns GoType which is *T for Null[T], or goType unchanged.
func NullAsPointer(goType GoType) GoType {
	if !IsNullValue(goType) {
		return goType
	}
	element := goType.Composite.Arguments[0]
	if element.Composite != nil {
		return goType
	}
	return GoType{Composite: nil, Package: element.Package, Name: "*" + element.Name}
}

// IsNullValue reports whether a Go type is an instance of the generated Null type, which
// holds a nullable value in place with a Valid flag, rather than a pointer.
//
// Takes goType (GoType) which is the Go type.
//
// Returns bool which is true for Null[T].
func IsNullValue(goType GoType) bool {
	return goType.Composite != nil && goType.Composite.Kind == GoCompositeInstance && goType.Composite.Value != nil &&
		goType.Composite.Value.Package == "" && goType.Composite.Value.Name == NullTypeName && len(goType.Composite.Arguments) == 1
}

// NewGoInstance returns the instance of a generic Go type with the given type arguments,
// such as opt.Option[uuid.UUID].
//
// Takes generic (GoType) which is the generic type, by its package and name.
// Takes arguments (...GoType) which are the type arguments, in order.
//
// Returns GoType which is the instance.
func NewGoInstance(generic GoType, arguments ...GoType) GoType {
	return GoType{
		Composite: &GoComposite{Key: nil, Value: &generic, Fields: nil, Arguments: arguments, Kind: GoCompositeInstance},
		Package:   "",
		Name:      "",
	}
}

// GoComposite describes a Go map or struct type, or an instance of a generic type, whose
// parts are themselves Go types.
type GoComposite struct {
	// Key is the key type of a map.
	Key *GoType

	// Value is the value type of a map, or the generic type of an instance.
	Value *GoType

	// Fields are the fields of a struct, in order.
	Fields []GoField

	// Arguments are the type arguments of an instance of a generic type, in order.
	Arguments []GoType

	// Kind says whether the type is a map, a struct or an instance.
	Kind GoCompositeKind
}

// GoField is one field of a composite struct type.
type GoField struct {
	// Name is the field's exported Go name.
	Name string

	// Tag is the field's struct tag, without the back quotes, or empty for none.
	Tag string

	// Type is the field's Go type.
	Type GoType
}

// GeneratedFile represents a single generated source file.
type GeneratedFile struct {
	// Name is the filename (e.g. "models.go", "users.sql.go").
	Name string

	// Content is the formatted source code.
	Content []byte
}
