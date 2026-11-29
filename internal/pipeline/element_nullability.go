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

package pipeline

import (
	"context"
	"fmt"
	"slices"

	cataloguebuilder "seagull.sh/seagull/internal/catalogue"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqlanalysis"
	"seagull.sh/seagull/internal/sqlmodel"
)

// elementSettings selects the SQL policies shared by standalone analysis and generation.
//
// Takes configured ([]gotypes.TypeOverride) which contains the generation overrides.
//
// Returns []sqlmodel.ColumnOverride which holds column-specific element policies.
// Returns []sqlanalysis.NullabilityOverride which holds SQL-type element policies.
func elementSettings(configured []gotypes.TypeOverride) ([]sqlmodel.ColumnOverride, []sqlanalysis.NullabilityOverride) {
	var columns []sqlmodel.ColumnOverride
	var types []sqlanalysis.NullabilityOverride
	for _, override := range configured {
		if override.NonNullElements == nil {
			continue
		}
		if override.Column != "" {
			columns = append(columns, sqlmodel.ColumnOverride{Column: override.Column, NonNullElements: new(*override.NonNullElements), Declaration: nil})
		} else {
			types = append(types, sqlanalysis.NullabilityOverride{SQLTypeName: override.SQLTypeName, NonNullElements: *override.NonNullElements, Column: ""})
		}
	}
	return columns, types
}

// elementNullability returns which elements of arrays and lists, and which values of
// maps, the generation holds as nullable. These are those the dialect's engine can hold
// NULL in, unless the preset or a type override of their type declares them non-null.
//
// A column's own choice is read from the column when the policy is applied.
//
// Takes catalogue (*sqlmodel.Catalogue) which resolves a type override's enum and
// composite type names.
//
// Returns *resolve.ElementNullability which decides them.
func (p *Analyser) elementNullability(catalogue *sqlmodel.Catalogue) *resolve.ElementNullability {
	var holds func(sqlmodel.SQLType) bool
	if holder := p.bound.ElementNullability; holder != nil {
		holds = holder.HoldsNullElements
	}
	builtins := p.bound.Dialect.BuiltinTypes()
	choices := make([]resolve.ElementTypeChoice, 0, len(p.typeNullability))
	for _, override := range p.typeNullability {
		choices = append(choices, resolve.ElementTypeChoice{
			SQLType: resolve.DeclaredType(builtins, catalogue, override.SQLTypeName),
			NonNull: override.NonNullElements,
		})
	}
	return resolve.NewElementNullability(holds, p.nonNullElements, choices)
}

// parameterElementNullability adapts element nullability for parameter binding. If the
// driver cannot bind NULL elements, only explicit parameter or column declarations remain
// nullable, allowing the emitter's CheckerPort to reject them.
//
// Takes elements (*resolve.ElementNullability) which decides the elements of the
// generation's values.
//
// Returns *resolve.ElementNullability which decides the parameters' elements.
// Returns error which wraps fault.ErrPanic when the emitter's BindsNullElements panicked.
func (p *Pipeline) parameterElementNullability(ctx context.Context, elements *resolve.ElementNullability) (*resolve.ElementNullability, error) {
	binder := p.emitterCapabilities.NullElements
	if binder == nil {
		return elements, nil
	}
	bound, err := bindsNullElements(ctx, binder, new(p.info.Facts.Clone()))
	if err != nil {
		return nil, err
	}
	if bound {
		return elements, nil
	}
	return elements.DeclaredOnly(), nil
}

// modelCatalogue returns a copy of the catalogue whose table and view columns hold the
// element nullability the generated models are written with, so a model's array field is
// a slice of pointers where a query's result would be.
//
// The catalogue given is not changed, so the analysis, and every parameter typed from a
// column, keeps the declared types. A nil schema, table or view entry is passed over.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the schema.
// Takes elements (*resolve.ElementNullability) which decides the elements' nullability.
//
// Returns *sqlmodel.Catalogue which is the marked copy.
func modelCatalogue(catalogue *sqlmodel.Catalogue, elements *resolve.ElementNullability) *sqlmodel.Catalogue {
	copied := cataloguebuilder.Clone(catalogue)
	if copied == nil {
		return nil
	}
	for _, schema := range copied.Schemas {
		if schema == nil {
			continue
		}
		for _, table := range schema.Tables {
			if table != nil {
				markColumnElements(table.Columns, elements)
			}
		}
		for _, view := range schema.Views {
			if view != nil {
				markColumnElements(view.Columns, elements)
			}
		}
	}
	return copied
}

// markColumnElements marks the elements of each column's values as the element
// nullability decides, reading the column's own choice from it. A column whose array
// dimensions the catalogue keeps apart from its type gets its marked element type back.
//
// Takes columns ([]sqlmodel.Column) which are updated in place.
// Takes elements (*resolve.ElementNullability) which decides the elements' nullability.
func markColumnElements(columns []sqlmodel.Column, elements *resolve.ElementNullability) {
	for index := range columns {
		column := &columns[index]
		marked := elements.Apply(column.ValueType(), column.NonNullElements)
		for range min(max(column.ArrayDimensions, 0), sqlmodel.MaxArrayDimensions) {
			if marked.ElementType == nil {
				break
			}
			marked = *marked.ElementType
		}
		column.SQLType = marked
	}
}

// bindParameterElements applies the emitter's parameter policy to generation's parameter
// slice. The SQL product retains its independent engine nullability.
//
// Takes analysed (*analysis) which holds the SQL facts used to plan generation.
//
// Returns error when the emitter failed to describe its binding capabilities.
func (p *Pipeline) bindParameterElements(ctx context.Context, analysed *analysis) error {
	if p.emitterCapabilities.NullElements == nil {
		return nil
	}
	policy, err := p.parameterElementNullability(ctx, p.elementNullability(analysed.catalogue))
	if err != nil {
		return fmt.Errorf("analysing queries: %w", err)
	}
	for index, query := range analysed.queries {
		if len(analysed.facts[index].ParameterTypes) == 0 {
			continue
		}
		query.Parameters = slices.Clone(query.Parameters)
		for pos := range query.Parameters {
			param := &query.Parameters[pos]
			if !param.IsSlice {
				param.SQLType = policy.Apply(analysed.facts[index].ParameterTypes[pos], param.NonNullElements)
			}
		}
	}
	return nil
}
