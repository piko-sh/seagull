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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqlmodel"
)

// TypeMapper builds the mapping table for one generation run from the type slots and the
// user's type overrides.
type TypeMapper struct {
	// typeCatalogue holds the dialect's type catalogue, used to resolve an override's SQL
	// type name to the structured type it names.
	typeCatalogue *ast.TypeCatalogue

	// schema holds the schema catalogue, used to resolve an override's SQL type name to an
	// enum or composite type the migrations create. Nil resolves built-in names only.
	schema *sqlmodel.Catalogue
}

// NewTypeMapper creates a new type mapper with the given type catalogue.
//
// Takes typeCatalogue (*ast.TypeCatalogue) which holds the engine-specific SQL type
// definitions.
//
// Returns *TypeMapper which is ready to build mapping tables and resolve SQL-to-Go type
// mappings.
func NewTypeMapper(typeCatalogue *ast.TypeCatalogue) *TypeMapper {
	return &TypeMapper{
		typeCatalogue: typeCatalogue,
		schema:        nil,
	}
}

// WithSchema returns a copy of the mapper that also resolves an override's SQL type name
// to the enums and composite types of a schema catalogue, so an override such as `sql:
// mood` or `sql: public.mood` maps a type a migration creates.
//
// Takes schema (*sqlmodel.Catalogue) which holds the enums and composite types.
//
// Returns *TypeMapper which is the copy.
func (m *TypeMapper) WithSchema(schema *sqlmodel.Catalogue) *TypeMapper {
	return &TypeMapper{typeCatalogue: m.typeCatalogue, schema: schema}
}

// BuildMappingTable creates the mapping table from the supplied type slot layers and the
// user's type overrides.
//
// The structural mapping uses the slots of every layer, later layers taking precedence
// slot by slot (an emitter's TypeDefaulterPort slots, then the preset's slots). A zero
// slot in a layer leaves the lower layers in force. Type overrides rank above the
// structural mapping. A go_type directive on a column, and a column type override,
// outrank the whole table. Column overrides are applied to the catalogue instead, so this
// skips them, as it skips an override that names no Go type and declares only its
// elements' nullability.
//
// Takes overrides ([]TypeOverride) which holds user-provided SQL-to-Go type override
// definitions.
// Takes slotLayers (...gomodel.TypeSlots) which holds the slot layers, lowest precedence
// first.
//
// Returns *MappingTable which holds the combined mapping table.
func (m *TypeMapper) BuildMappingTable(
	overrides []TypeOverride,
	slotLayers ...gomodel.TypeSlots,
) *MappingTable {
	var mappings []Mapping
	for _, override := range overrides {
		if override.Column != "" || override.GoName == "" {
			continue
		}
		sqlType := resolve.DeclaredType(m.typeCatalogue, m.schema, override.SQLTypeName)
		goType := goast.WrittenGoType(override.GoPackage, override.GoName)

		schema := ""
		if sqlType.Category == sqlmodel.TypeCategoryEnum || sqlType.Category == sqlmodel.TypeCategoryComposite {
			schema = sqlType.Schema
		}
		mappings = append(mappings, Mapping{
			SQLCategory: sqlType.Category,
			SQLName:     sqlType.EngineName,
			SQLSchema:   schema,
			NotNull:     goType,
			Nullable:    goast.WrittenGoType(override.GoPackage, "*"+override.GoName),
		})
	}

	return &MappingTable{Destinations: nil,
		Namer:    nil,
		Mappings: mappings,
		Slots:    mergeSlotLayers(slotLayers),

		NullValues: false,
	}
}

// mergeSlotLayers folds slot layers into the slots in force, a later layer's non-zero
// slot replacing an earlier one.
//
// Takes layers ([]gomodel.TypeSlots) which holds the layers, lowest precedence first.
//
// Returns gomodel.TypeSlots which holds the slots in force.
func mergeSlotLayers(layers []gomodel.TypeSlots) gomodel.TypeSlots {
	var merged gomodel.TypeSlots
	for index := range layers {
		layer := layers[index]
		merged.Decimal = overlay(merged.Decimal, layer.Decimal)
		merged.Money = overlay(merged.Money, layer.Money)
		merged.BigInt = overlay(merged.BigInt, layer.BigInt)
		merged.JSON = overlay(merged.JSON, layer.JSON)
		merged.JSONScanInto = overlay(merged.JSONScanInto, layer.JSONScanInto)
		merged.Interval = overlay(merged.Interval, layer.Interval)
		merged.TimeOfDay = overlay(merged.TimeOfDay, layer.TimeOfDay)
		merged.IPAddress = overlay(merged.IPAddress, layer.IPAddress)
		merged.Enum = overlay(merged.Enum, layer.Enum)
		merged.Map = overlay(merged.Map, layer.Map)
		merged.Struct = overlay(merged.Struct, layer.Struct)
	}
	return merged
}

// overlay returns the upper slot when it is set, and the lower one otherwise.
//
// Takes lower (gomodel.TypeSlot) which is the slot in force so far.
// Takes upper (gomodel.TypeSlot) which is the higher-precedence layer's slot.
//
// Returns gomodel.TypeSlot which is the slot in force.
func overlay(lower gomodel.TypeSlot, upper gomodel.TypeSlot) gomodel.TypeSlot {
	if upper.IsZero() {
		return lower
	}
	return upper
}
