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

package gotypes

import (
	"strconv"
	"strings"

	"piko.sh/goastutil"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// structuralSlicePrefix marks a Go slice type.
const structuralSlicePrefix = "[]"

const (
	// goPackageTime is the import path of the time package.
	goPackageTime = "time"

	// goPackageDecimal is the import path of the arbitrary-precision decimal package exact
	// numeric types map to by default.
	goPackageDecimal = "github.com/cockroachdb/apd/v3"

	// goPackageUUID is the import path of the UUID package.
	goPackageUUID = "github.com/google/uuid"

	// goPackageNetIP is the import path of the IP address package.
	goPackageNetIP = "net/netip"

	// goTypeAny is the Go type a value of no known shape maps to.
	goTypeAny = "any"

	// goTypeString is the Go string type.
	goTypeString = "string"

	// goTypeByteSlice is the Go type a binary value maps to, nullable or not.
	goTypeByteSlice = "[]byte"

	// bitsInByte is the width of the narrowest Go integer, int8.
	bitsInByte = 8

	// bitsInShort is the width of int16.
	bitsInShort = 16

	// bitsInWord is the width of int32 and float32.
	bitsInWord = 32

	// bitsInLong is the width of int64, the widest fixed-width Go integer.
	bitsInLong = 64

	// jsonTagPrefix opens the struct tag naming a field's SQL name, the tag drivers that
	// read a struct by field name honour.
	jsonTagPrefix = "json:"
)

// structuralMapper maps a SQL type to a Go type by its category and attributes.
type structuralMapper struct {
	// table resolves the parts of a composite type, so an override applies to them too.
	table *MappingTable

	// namer names the Go type the generated package declares for an enum or a struct, or is
	// nil when no type is named.
	namer func(sqlType sqlmodel.SQLType) (string, bool)

	// slots holds the type slots in force. A zero slot keeps the built-in default.
	slots gomodel.TypeSlots

	// depth is the recursion depth through composite types.
	depth int
}

// goType maps a SQL type to its Go type by structure.
//
// Takes sqlType (sqlmodel.SQLType) which is the SQL type to map.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the Go type, or any for a type of no known shape.
func (m *structuralMapper) goType(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	switch sqlType.Category {
	case sqlmodel.TypeCategoryInteger:
		return m.integer(sqlType, nullable)
	case sqlmodel.TypeCategoryFloat:
		return named(floatName(sqlType.Width), nullable)
	case sqlmodel.TypeCategoryDecimal:
		return m.decimal(sqlType, nullable)
	case sqlmodel.TypeCategoryBoolean:
		return named("bool", nullable)
	case sqlmodel.TypeCategoryText:
		return named(goTypeString, nullable)
	case sqlmodel.TypeCategoryEnum:
		return m.enum(sqlType, nullable)
	case sqlmodel.TypeCategoryBinary, sqlmodel.TypeCategoryAggregateState:
		return gomodel.GoType{Composite: nil, Package: "", Name: goTypeByteSlice}
	case sqlmodel.TypeCategoryTemporal:
		return m.temporal(sqlType, nullable)
	case sqlmodel.TypeCategoryJSON, sqlmodel.TypeCategoryUnion:
		document := gomodel.GoType{Composite: nil, Package: "", Name: emit.InlineJSONTypeName}
		return fromSlot(m.slots.JSON, gomodel.TypeSlot{NotNull: document, Nullable: document}, nullable)
	case sqlmodel.TypeCategoryUUID:
		return qualified(goPackageUUID, "UUID", nullable)
	case sqlmodel.TypeCategoryNetwork:
		return m.network(sqlType, nullable)
	case sqlmodel.TypeCategoryArray:
		return m.array(sqlType)
	case sqlmodel.TypeCategoryMap:
		return m.mapType(sqlType, nullable)
	case sqlmodel.TypeCategoryStruct:
		return m.structType(sqlType, nullable)
	default:
		return named(goTypeAny, false)
	}
}

// integer maps an integer by its width and signedness. An integer wider than 64 bits goes
// through the BigInt slot, whose default is a decimal string, and an integer whose width
// the dialect did not give maps to a 64-bit Go integer.
//
// Takes sqlType (sqlmodel.SQLType) which is the integer type.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the Go integer type.
func (m *structuralMapper) integer(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	if sqlType.Width > bitsInLong {
		return fromSlot(m.slots.BigInt, namedSlot(goTypeString), nullable)
	}
	signed, unsigned := "int64", "uint64"
	switch {
	case sqlType.Width <= 0:
	case sqlType.Width <= bitsInByte:
		signed, unsigned = "int8", "uint8"
	case sqlType.Width <= bitsInShort:
		signed, unsigned = "int16", "uint16"
	case sqlType.Width <= bitsInWord:
		signed, unsigned = "int32", "uint32"
	}
	if sqlType.Unsigned {
		return named(unsigned, nullable)
	}
	return named(signed, nullable)
}

// enum maps an enum through the Enum slot, or, when it is zero, to the named type the
// namer gives it, or to string when the namer gives it none.
//
// Takes sqlType (sqlmodel.SQLType) which is the enum type.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the Go type.
func (m *structuralMapper) enum(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	if resolved := m.slots.Enum.Resolved(); !resolved.IsZero() {
		return fromSlot(resolved, gomodel.TypeSlot{}, nullable)
	}
	if name, ok := m.declaredName(sqlType); ok {
		return named(name, nullable)
	}
	return named(goTypeString, nullable)
}

// declaredName returns the name of the Go type the generated package declares for a SQL
// type, when the namer gives it one.
//
// Takes sqlType (sqlmodel.SQLType) which is the enum or struct type.
//
// Returns string which is the declared type's name.
// Returns bool which is true when the namer names the type.
func (m *structuralMapper) declaredName(sqlType sqlmodel.SQLType) (string, bool) {
	if m.namer == nil {
		return "", false
	}
	return m.namer(sqlType)
}

// decimal maps an exact decimal through the Decimal slot, and an amount of money through
// the Money slot, whose default is a string so currency symbols and locale-specific
// formatting do not need to be parsed as a decimal.
//
// Takes sqlType (sqlmodel.SQLType) which is the decimal type.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the Go type.
func (m *structuralMapper) decimal(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	if sqlType.Monetary {
		return fromSlot(m.slots.Money, namedSlot(goTypeString), nullable)
	}
	decimal := gomodel.TypeSlot{
		NotNull:  gomodel.GoType{Composite: nil, Package: goPackageDecimal, Name: "Decimal"},
		Nullable: gomodel.GoType{Composite: nil, Package: goPackageDecimal, Name: "*Decimal"},
	}
	if resolved := m.slots.Decimal.Resolved(); !resolved.IsZero() {
		decimal = resolved
	}
	return fromSlot(gomodel.TypeSlot{}, decimal, nullable)
}

// temporal maps SQL temporal types to Go types using time.Time for dates and timestamps
// and configured slots for times and intervals. Zone-aware times default to strings
// because drivers may lack a suitable Go type.
//
// Takes sqlType (sqlmodel.SQLType) which is the temporal type.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the Go type.
func (m *structuralMapper) temporal(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	timestamp := gomodel.TypeSlot{NotNull: qualified(goPackageTime, "Time", false), Nullable: qualified(goPackageTime, "Time", true)}
	switch sqlType.Temporal {
	case sqlmodel.TemporalKindInterval:
		return fromSlot(m.slots.Interval, namedSlot(goTypeString), nullable)
	case sqlmodel.TemporalKindTime:
		if sqlType.TimeZone {
			return fromSlot(m.slots.TimeOfDay, namedSlot(goTypeString), nullable)
		}
		return fromSlot(m.slots.TimeOfDay, timestamp, nullable)
	default:
		return fromSlot(gomodel.TypeSlot{}, timestamp, nullable)
	}
}

// network maps a single IP address through the IPAddress slot, whose default is
// netip.Addr. Other network values have no single Go type and map to any.
//
// Takes sqlType (sqlmodel.SQLType) which is the network type.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the Go type.
func (m *structuralMapper) network(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	if sqlType.Network != sqlmodel.NetworkKindAddress {
		return named(goTypeAny, false)
	}
	address := gomodel.TypeSlot{
		NotNull:  gomodel.GoType{Composite: nil, Package: goPackageNetIP, Name: "Addr"},
		Nullable: gomodel.GoType{Composite: nil, Package: goPackageNetIP, Name: "*Addr"},
	}
	return fromSlot(m.slots.IPAddress, address, nullable)
}

// array maps an array to a slice of its element's Go type, using the nullable mapping
// when the element type permits NULL. A NULL array is a nil slice, so the array's own
// nullability changes nothing.
//
// Takes sqlType (sqlmodel.SQLType) which is the array type.
//
// Returns gomodel.GoType which is the slice type, nullable or not.
func (m *structuralMapper) array(sqlType sqlmodel.SQLType) gomodel.GoType {
	if sqlType.ElementType == nil || m.depth >= sqlmodel.MaxTypeDepth {
		return named(structuralSlicePrefix+goTypeAny, false)
	}
	element := m.part(*sqlType.ElementType, sqlType.ElementType.Nullable)
	element.Name = structuralSlicePrefix + element.Name
	return element
}

// mapType maps a key-value map through the Map slot, or, when it is zero, to a Go map of
// its key's and value's Go types. A key rejected by comparableGoType makes the whole type
// any.
//
// Takes sqlType (sqlmodel.SQLType) which is the map type.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the Go type.
func (m *structuralMapper) mapType(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	if resolved := m.slots.Map.Resolved(); !resolved.IsZero() {
		return fromSlot(resolved, gomodel.TypeSlot{}, nullable)
	}
	if sqlType.KeyType == nil || sqlType.ElementType == nil || m.depth >= sqlmodel.MaxTypeDepth {
		return named(goTypeAny, false)
	}
	key := m.part(*sqlType.KeyType, false)
	if !comparableGoType(key) {
		return named(goTypeAny, false)
	}
	return gomodel.NewGoMap(key, m.part(*sqlType.ElementType, sqlType.ElementType.Nullable))
}

// structType chooses the Go representation of a SQL struct.
//
// Named fields use the configured struct mapping or a generated struct. Positional fields
// use []any, and an empty struct uses any.
//
// Takes sqlType (sqlmodel.SQLType) which is the struct type.
// Takes nullable (bool) which selects a pointer to the struct.
//
// Returns gomodel.GoType which is the Go type.
func (m *structuralMapper) structType(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	if len(sqlType.StructFields) == 0 || m.depth >= sqlmodel.MaxTypeDepth {
		return named(goTypeAny, false)
	}
	if !hasNamedFields(&sqlType) {
		return named(structuralSlicePrefix+goTypeAny, false)
	}
	if resolved := m.slots.Struct.Resolved(); !resolved.IsZero() {
		return fromSlot(resolved, gomodel.TypeSlot{}, nullable)
	}
	if name, ok := m.declaredName(sqlType); ok {
		return named(name, nullable)
	}
	fields := make([]gomodel.GoField, 0, len(sqlType.StructFields))
	taken := make(map[string]struct{}, len(sqlType.StructFields))
	for index := range sqlType.StructFields {
		field := &sqlType.StructFields[index]
		fields = append(fields, gomodel.GoField{
			Name: goastutil.ReserveIdentifier(goast.SnakeToPascalCase(field.Name), taken),
			Tag:  jsonTagPrefix + strconv.Quote(field.Name),
			Type: m.part(field.SQLType, field.SQLType.Nullable),
		})
	}
	goType := gomodel.NewGoStruct(fields)
	if nullable {
		goType.Name = "*"
	}
	return goType
}

// part maps one part of a composite type, an element, a key, a value or a field, through
// the table, so overrides apply to it too.
//
// Takes sqlType (sqlmodel.SQLType) which is the part's type.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the part's Go type.
func (m *structuralMapper) part(sqlType sqlmodel.SQLType, nullable bool) gomodel.GoType {
	if m.table != nil {
		return m.table.resolveDepth(sqlType, nullable, m.depth+1)
	}
	child := &structuralMapper{table: nil, namer: m.namer, slots: m.slots, depth: m.depth + 1}
	return child.goType(sqlType, nullable)
}

// floatName returns the Go float type of a width, float32 for 32 bits or fewer and
// float64 otherwise, including when the dialect did not give a width.
//
// Takes width (int) which is the float's width in bits.
//
// Returns string which is the Go type name.
func floatName(width int) string {
	if width > 0 && width <= bitsInWord {
		return "float32"
	}
	return "float64"
}

// hasNamedFields reports whether a struct type has fields and every one of them is named.
//
// Takes sqlType (*sqlmodel.SQLType) which is the struct type.
//
// Returns bool which is true when every field has a name it is addressed by.
func hasNamedFields(sqlType *sqlmodel.SQLType) bool {
	if len(sqlType.StructFields) == 0 {
		return false
	}
	for index := range sqlType.StructFields {
		if sqlType.StructFields[index].Positional || sqlType.StructFields[index].Name == "" {
			return false
		}
	}
	return true
}

// comparableGoType reports whether the mapper accepts a Go type as a map key. It rejects
// composite types, any and slice spellings, and assumes other named types are comparable.
//
// Takes goType (gomodel.GoType) which is the candidate key type.
//
// Returns bool which is true when the mapper accepts the key type.
func comparableGoType(goType gomodel.GoType) bool {
	if goType.Composite != nil || goType.Name == goTypeAny {
		return false
	}
	return !strings.HasPrefix(goType.Name, structuralSlicePrefix)
}

// named returns a built-in Go type, or a pointer to it when nullable.
//
// Takes name (string) which is the Go type name.
// Takes nullable (bool) which selects the pointer form.
//
// Returns gomodel.GoType which is the Go type.
func named(name string, nullable bool) gomodel.GoType {
	if nullable {
		name = "*" + name
	}
	return gomodel.GoType{Composite: nil, Package: "", Name: name}
}

// qualified returns a Go type from an imported package, or a pointer to it when nullable.
//
// Takes importPath (string) which is the package's import path.
// Takes name (string) which is the Go type name.
// Takes nullable (bool) which selects the pointer form.
//
// Returns gomodel.GoType which is the Go type.
func qualified(importPath string, name string, nullable bool) gomodel.GoType {
	if nullable {
		name = "*" + name
	}
	return gomodel.GoType{Composite: nil, Package: importPath, Name: name}
}

// namedSlot returns the slot of a built-in Go type. The slot holds the type itself, and a
// pointer to it for a nullable value.
//
// Takes name (string) which is the Go type name.
//
// Returns gomodel.TypeSlot which holds both forms.
func namedSlot(name string) gomodel.TypeSlot {
	return gomodel.TypeSlot{NotNull: named(name, false), Nullable: named(name, true)}
}

// fromSlot picks a Go type from a slot, falling back to a default slot when the slot is
// zero.
//
// Takes slot (gomodel.TypeSlot) which is the configured slot, possibly zero.
// Takes fallback (gomodel.TypeSlot) which is the built-in default.
// Takes nullable (bool) which selects the nullable Go type.
//
// Returns gomodel.GoType which is the chosen Go type.
func fromSlot(slot gomodel.TypeSlot, fallback gomodel.TypeSlot, nullable bool) gomodel.GoType {
	chosen := slot.Resolved()
	if chosen.IsZero() {
		chosen = fallback
	}
	if nullable {
		return chosen.Nullable
	}
	return chosen.NotNull
}
