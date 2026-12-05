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

package catalogue

import (
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// arrayNamer is supplied by dialects that allocate separately named array types.
type arrayNamer interface {
	// TypeArrayName returns a candidate array name for an element type.
	//
	// Takes element (string) which is the element type's name.
	// Takes attempt (int) which counts earlier candidates that were taken, from zero.
	//
	// Returns string which is the candidate name, or empty when none remain.
	TypeArrayName(element string, attempt int) string

	// TypeArrayElement returns the element type name that an array name defaults to.
	//
	// Takes name (string) which is the array type's name.
	//
	// Returns string which is the element type's name, or empty when name is not an array
	// spelling.
	TypeArrayElement(name string) string
}

// arrayOwner holds the catalogue object that owns a particular array. A replayed enum
// with no exceptional allocation uses the dialect's first candidate.
type arrayOwner struct {
	// member is the range or multirange that owns the array, or nil.
	member *sqlmodel.RangeType

	// enum is the enum that owns the array, or nil.
	enum *sqlmodel.Enum
}

// exists reports whether the owner refers to a range member or an enum.
//
// Returns bool which is true when member or enum is set.
func (o arrayOwner) exists() bool { return o.member != nil || o.enum != nil }

// store sets the owner's array name, creating an enum's array record when needed.
//
// Takes name (string) which is the array's name.
//
// Returns *sqlmodel.TypeArray which is the owner's array record.
func (o arrayOwner) store(name string) *sqlmodel.TypeArray {
	if o.member != nil {
		o.member.Array.Name = name
		return &o.member.Array
	}
	if o.enum.Array == nil {
		o.enum.Array = &sqlmodel.TypeArray{}
	}
	o.enum.Array.Name = name
	return o.enum.Array
}

// elementName returns the canonical name of the underlying type.
//
// Returns string which is the range member's or enum's name.
func (o arrayOwner) elementName() string {
	if o.member != nil {
		return o.member.Name
	}
	return o.enum.Name
}

// arrayNamed looks up an ordinary array through its element. Only exceptional spellings
// need a reverse index, including displaced and truncated names.
//
// Takes schema (*sqlmodel.Schema) which is the schema searched.
// Takes name (string) which is the array's written name.
//
// Returns arrayOwner which owns the array, or the zero owner when none does.
func (b *catalogueBuilder) arrayNamed(schema *sqlmodel.Schema, name string) arrayOwner {
	if owner := b.arrayAliases[schema][name]; owner.exists() {
		return owner
	}
	namer, ok := b.engine.(arrayNamer)
	if !ok {
		return arrayOwner{}
	}
	element := namer.TypeArrayElement(name)
	if element == "" {
		return arrayOwner{}
	}
	key := b.key(element)
	if member := schema.RangeTypes[key]; member != nil && member.Array.Name == name {
		return arrayOwner{member: member, enum: nil}
	}
	enum := schema.Enums[key]
	if enum != nil && ((enum.Array != nil && enum.Array.Name == name) || (enum.Array == nil && b.hasImplicitEnumArray(enum))) {
		return arrayOwner{member: nil, enum: enum}
	}
	return arrayOwner{}
}

// hasImplicitEnumArray recognises a replayed enum with its default array spelling. Plain
// SQL replay starts from empty schemas and deliberately omits origins.
//
// Takes enum (*sqlmodel.Enum) which is the enum to check.
//
// Returns bool which is true when the enum has a migration origin or the replay omits
// origins.
func (b *catalogueBuilder) hasImplicitEnumArray(enum *sqlmodel.Enum) bool {
	return enum.Origin.Filename != "" || b.withoutOrigins
}

// assignArray records the current name. Ordinary enum arrays are implicit until they
// receive a comment or the database assigns an exceptional name.
//
// Takes schema (*sqlmodel.Schema) which holds the owner.
// Takes owner (arrayOwner) which owns the array.
// Takes name (string) which is the array's name, and empty leaves it unassigned.
func (b *catalogueBuilder) assignArray(schema *sqlmodel.Schema, owner arrayOwner, name string) {
	namer, ok := b.engine.(arrayNamer)
	if !ok || name == "" {
		return
	}
	unusual := namer.TypeArrayElement(name) != owner.elementName()
	if unusual {
		if b.arrayAliases == nil {
			b.arrayAliases = make(map[*sqlmodel.Schema]map[string]arrayOwner)
		}
		if b.arrayAliases[schema] == nil {
			b.arrayAliases[schema] = make(map[string]arrayOwner)
		}
		b.arrayAliases[schema][name] = owner
	}
	if unusual || owner.member != nil || owner.enum.Array != nil {
		owner.store(name)
	}
}

// enumArrayName returns an explicitly recorded spelling, or the default for an enum
// declared in the replay.
//
// Takes enum (*sqlmodel.Enum) which owns the array.
//
// Returns string which is the array's name, or empty when it has none.
func (b *catalogueBuilder) enumArrayName(enum *sqlmodel.Enum) string {
	if enum.Array != nil {
		return enum.Array.Name
	}
	if naming, ok := b.engine.(arrayNamer); ok && b.hasImplicitEnumArray(enum) {
		return naming.TypeArrayName(enum.Name, 0)
	}
	return ""
}

// forgetEnumArray releases a spelling that cannot be inferred from the enum name.
//
// Takes schema (*sqlmodel.Schema) which holds the enum.
// Takes enum (*sqlmodel.Enum) which owns the array, and nil does nothing.
func (b *catalogueBuilder) forgetEnumArray(schema *sqlmodel.Schema, enum *sqlmodel.Enum) {
	if enum != nil && enum.Array != nil {
		delete(b.arrayAliases[schema], enum.Array.Name)
	}
}

// availableArrayName selects the first free candidate in the element's namespace.
//
// Takes schema (*sqlmodel.Schema) which is the namespace searched.
// Takes element (string) which is the element type's name.
//
// Returns string which is the free name, or empty when the dialect names no arrays or has
// no candidate left.
func (b *catalogueBuilder) availableArrayName(schema *sqlmodel.Schema, element string) string {
	naming, ok := b.engine.(arrayNamer)
	if !ok {
		return ""
	}
	for attempt := 0; ; attempt++ {
		name := naming.TypeArrayName(element, attempt)
		if name == "" {
			return ""
		}
		key := b.key(name)
		if !typeTaken(schema, key) && !b.relationRowType(schema, key) && !b.arrayNamed(schema, name).exists() {
			return name
		}
	}
}

// claimEnumName handles an enum declared or renamed onto an implicit array.
//
// Takes schema (*sqlmodel.Schema) which receives the enum.
// Takes name (string) which is the enum's new name.
//
// Returns error when the dialect protects enum array names and an array already has the
// name.
func (b *catalogueBuilder) claimEnumName(schema *sqlmodel.Schema, name string) error {
	if b.info.DDL.ProtectsEnumArrayNames {
		if b.arrayNamed(schema, name).exists() {
			return duplicateObject("type %s already exists", qualifiedName(schema.Name, name))
		}
	} else {
		b.claimArrayName(schema, name)
	}
	return nil
}

// claimArrayName moves an existing implicit array aside for an explicit declaration.
//
// Takes schema (*sqlmodel.Schema) which receives the declaration.
// Takes name (string) which is the declared type's name.
func (b *catalogueBuilder) claimArrayName(schema *sqlmodel.Schema, name string) {
	if owner := b.arrayNamed(schema, name); owner.exists() {
		replacement := b.availableArrayName(schema, name)
		delete(b.arrayAliases[schema], name)
		b.assignArray(schema, owner, replacement)
	}
}

// rangeSchema resolves a declaration only in a supplied namespace.
//
// Takes name (string) which is the written schema, or empty for the creation schema.
//
// Returns *sqlmodel.Schema which is the resolved schema.
// Returns error when the creation schema is uncertain or the schema does not exist.
func (b *catalogueBuilder) rangeSchema(name string) (*sqlmodel.Schema, error) {
	if name == "" {
		name = b.creationSchema()
		if !b.rowTypePathKnown(name) {
			return nil, refused(errUncertainTypePath, "cannot determine the creation schema on the session search path")
		}
	}
	schema := b.catalogue.Schemas[b.key(name)]
	if schema == nil {
		return nil, unknownObject("schema %s not found", name)
	}
	return schema, nil
}

// applyCreateRange reserves both explicit names before allocating either array.
//
// Takes op (*ast.CreateRange) which declares the range and its multirange.
// Takes origin (sqlmodel.MigrationOrigin) which is recorded on both members.
//
// Returns error when a schema is missing, either name is taken, or the subtype is
// unknown.
func (b *catalogueBuilder) applyCreateRange(op *ast.CreateRange, origin sqlmodel.MigrationOrigin) error {
	source, err := b.rangeSchema(op.Type.Schema)
	if err != nil {
		return err
	}
	companion := source
	if !op.DefaultCompanion {
		companion, err = b.rangeSchema(op.Companion.Schema)
		if err != nil {
			return err
		}
	}
	if source == companion && b.sameName(op.Type.Name, op.Companion.Name) {
		return duplicateObject("type %s already exists", qualifiedName(source.Name, op.Type.Name))
	}
	first := sqlmodel.TableName{Schema: source.Name, Name: op.Type.Name}
	second := sqlmodel.TableName{Schema: companion.Name, Name: op.Companion.Name}
	for _, target := range []sqlmodel.TableName{first, second} {
		schema := b.catalogue.Schemas[b.key(target.Schema)]
		if taken, err := b.takenTypeName(schema, target.Name, false); taken {
			return err
		}
		if b.relationRowType(schema, b.key(target.Name)) {
			return duplicateObject("type %s already exists", qualifiedName(target.Schema, target.Name))
		}
	}
	subtype := b.resolveNamedType(op.Subtype)
	if subtype.Category == sqlmodel.TypeCategoryUnknown {
		return refused(errUnknownObject, "cannot establish the declared range subtype %s", subtype.EngineName)
	}
	b.claimArrayName(source, first.Name)
	b.claimArrayName(companion, second.Name)
	r := &sqlmodel.RangeType{Name: first.Name, Schema: first.Schema, Peer: second, Subtype: &subtype, Array: sqlmodel.TypeArray{}, Comment: "", Multirange: false, Origin: origin}
	multi := &sqlmodel.RangeType{Name: second.Name, Schema: second.Schema, Peer: first, Multirange: true, Subtype: nil, Array: sqlmodel.TypeArray{}, Comment: "", Origin: origin}
	putRange(source, b.key(r.Name), r)
	putRange(companion, b.key(multi.Name), multi)
	b.assignArray(source, arrayOwner{member: r, enum: nil}, b.availableArrayName(source, r.Name))
	b.assignArray(companion, arrayOwner{member: multi, enum: nil}, b.availableArrayName(companion, multi.Name))
	return nil
}

// putRange files a range member in a schema, creating the map when needed.
//
// Takes schema (*sqlmodel.Schema) which receives the member.
// Takes key (string) which is the member's catalogue key.
// Takes member (*sqlmodel.RangeType) which is the range or multirange.
func putRange(schema *sqlmodel.Schema, key string, member *sqlmodel.RangeType) {
	if schema.RangeTypes == nil {
		schema.RangeTypes = make(map[string]*sqlmodel.RangeType)
	}
	schema.RangeTypes[key] = member
}

// moveRangeMember updates the other member's link and moves the member's array.
//
// Takes source (*sqlmodel.Schema) which holds the member now.
// Takes target (*sqlmodel.Schema) which receives the member.
// Takes member (*sqlmodel.RangeType) which is the range or multirange moved.
// Takes name (string) which is the member's new name.
func (b *catalogueBuilder) moveRangeMember(source, target *sqlmodel.Schema, member *sqlmodel.RangeType, name string) {
	peerSchema := b.catalogue.Schemas[b.key(member.Peer.Schema)]
	var peer *sqlmodel.RangeType
	if peerSchema != nil {
		peer = peerSchema.RangeTypes[b.key(member.Peer.Name)]
	}
	if source == target && b.sameName(name, member.Name) {
		return
	}
	delete(b.arrayAliases[source], member.Array.Name)
	delete(source.RangeTypes, b.key(member.Name))
	member.Schema, member.Name = target.Name, name
	b.claimArrayName(target, name)
	putRange(target, b.key(name), member)
	member.Array.Name = ""
	b.assignArray(target, arrayOwner{member: member, enum: nil}, b.availableArrayName(target, name))
	if peer != nil {
		peer.Peer = sqlmodel.TableName{Schema: target.Name, Name: name}
	}
}

// moveEnum keeps its array attached to the element.
//
// A rename allocates a name for the new spelling. A schema move carries the existing
// spelling.
//
// Takes source (*sqlmodel.Schema) which holds the enum now.
// Takes target (*sqlmodel.Schema) which receives the enum.
// Takes enum (*sqlmodel.Enum) which is the enum moved.
// Takes name (string) which is the enum's new name.
func (b *catalogueBuilder) moveEnum(source, target *sqlmodel.Schema, enum *sqlmodel.Enum, name string) {
	if source == target && b.sameName(enum.Name, name) {
		return
	}
	b.forgetEnumArray(source, enum)
	delete(source.Enums, b.key(enum.Name))
	array := ""
	if enum.Array != nil {
		array = enum.Array.Name
	}
	if !b.sameName(name, enum.Name) {
		array = b.availableArrayName(target, name)
	}
	enum.Name, enum.Schema = name, target.Name
	target.Enums[b.key(name)] = enum
	b.assignArray(target, arrayOwner{member: nil, enum: enum}, array)
}

// dropRange drops both members and their arrays when the range is dropped. An independent
// multirange or a referring table column prevents a plain drop.
//
// Takes schema (*sqlmodel.Schema) which holds the member.
// Takes member (*sqlmodel.RangeType) which is the range to drop.
// Takes cascade (bool) which drops dependent columns instead of refusing.
//
// Returns error when member is a multirange, or dependent columns block or fail the drop.
func (b *catalogueBuilder) dropRange(schema *sqlmodel.Schema, member *sqlmodel.RangeType, cascade bool) error {
	if member.Multirange {
		return refused(errDependentType, "cannot drop multirange %s because its range %s requires it", member.Name, member.Peer.Name)
	}
	columns := b.dependentColumns(func(value *sqlmodel.SQLType) bool { return rangeColumnUses(value, member) })
	if err := b.checkDependentColumns(member.Name, columns, cascade); err != nil {
		return err
	}
	if err := b.dropDependentColumns(columns); err != nil {
		return err
	}
	if companion := b.catalogue.Schemas[b.key(member.Peer.Schema)]; companion != nil {
		key := b.key(member.Peer.Name)
		if peer := companion.RangeTypes[key]; peer != nil {
			delete(b.arrayAliases[companion], peer.Array.Name)
		}
		delete(companion.RangeTypes, key)
	}
	delete(b.arrayAliases[schema], member.Array.Name)
	delete(schema.RangeTypes, b.key(member.Name))
	return nil
}

// rangeColumnUses reports whether a column uses the range or its multirange.
//
// Takes value (*sqlmodel.SQLType) which is the column type, searched through array
// elements.
// Takes member (*sqlmodel.RangeType) which is the range.
//
// Returns bool which is true when the type refers to the range or its peer.
func rangeColumnUses(value *sqlmodel.SQLType, member *sqlmodel.RangeType) bool {
	for depth := 0; value != nil && depth < sqlmodel.MaxTypeDepth; depth++ {
		if value.Category == sqlmodel.TypeCategoryRange {
			return (value.Schema == member.Schema && value.EngineName == member.Name) ||
				(value.Schema == member.Peer.Schema && value.EngineName == member.Peer.Name)
		}
		value = value.ElementType
	}
	return false
}
