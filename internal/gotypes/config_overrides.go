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
	"fmt"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// TypeOverride customises a SQL type's or column's Go type, collection element
// nullability or field tags. Exactly one of SQLTypeName and Column is set.
type TypeOverride struct {
	// NonNullElements controls whether collection elements and map values can be NULL where
	// the engine permits them. Nil keeps the preset's choice.
	NonNullElements *bool

	// StructTags adds tags to fields using a column override, with {name} replaced by the
	// field's JSON name. A json key replaces that tag, and sgl.column directives take
	// precedence.
	StructTags map[string]string

	// SQLTypeName is the SQL type to override (e.g. "public.custom_type").
	SQLTypeName string

	// Column is the column to override, as "table.column" or "schema.table.column". A column
	// override changes the Go type of that column wherever a query returns it, as a
	// migration go_type column directive does, and ranks below such a directive.
	Column string

	// GoPackage is the Go import path for the target type.
	GoPackage string

	// GoName selects the override's Go type. Empty preserves the mapped type when only
	// NonNullElements or StructTags is configured.
	GoName string
}

// ColumnSettings selects the column declarations the SQL catalogue can apply.
//
// Takes overrides ([]TypeOverride) which holds the configured type and column overrides.
//
// Returns []sqlmodel.ColumnOverride which carries raw destinations and column metadata.
func ColumnSettings(overrides []TypeOverride) []sqlmodel.ColumnOverride {
	var columns []sqlmodel.ColumnOverride
	for _, override := range overrides {
		if override.Column == "" || override.GoName == "" && len(override.StructTags) == 0 {
			continue
		}
		columns = append(columns, sqlmodel.ColumnOverride{Column: override.Column, Declaration: override.columnDeclaration(), NonNullElements: nil})
	}
	return columns
}

// columnDeclaration records a configured column destination with its written type.
//
// Returns *sqlmodel.TypeDeclaration which describes the configured column type, or is nil
// when incomplete.
func (override TypeOverride) columnDeclaration() *sqlmodel.TypeDeclaration {
	if override.Column == "" || override.GoName == "" {
		return nil
	}
	text := override.GoName
	if override.GoPackage != "" {
		markers, base := goast.CutTypeMarkers(text)
		text = markers + override.GoPackage + "." + base
	}
	return &sqlmodel.TypeDeclaration{Text: text, Target: override.Column, Filename: "", Span: diagbuild.TextSpan{}}
}

// UnusableTypeOverride reports a type override whose Go type the generator cannot write.
// An override that names no Go type and declares only its elements' nullability or its
// struct tags keeps the mapped Go type and is usable.
//
// Takes override (TypeOverride) which is the configured override.
//
// Returns diag.SourceError which is the Q049 error naming the override and the problem.
// Returns bool which is true when the Go type is unusable.
func UnusableTypeOverride(override TypeOverride) (diag.SourceError, bool) {
	if override.GoName == "" && override.GoPackage == "" && (override.NonNullElements != nil || len(override.StructTags) > 0) {
		return diag.SourceError{}, false
	}
	goType := gomodel.GoType{Composite: nil, Package: override.GoPackage, Name: override.GoName}
	problem := CheckGoTypeOverride(goType)
	if problem == "" {
		return diag.SourceError{}, false
	}
	target := fmt.Sprintf("SQL type %q", override.SQLTypeName)
	if override.Column != "" {
		target = fmt.Sprintf("column %q", override.Column)
	}
	written := goType.Name
	if goType.Package != "" {
		written = goType.Package + "." + goType.Name
	}
	return diagbuild.NewErrorBuilder("").At(
		diagbuild.TextSpan{Line: 0, Column: 0, EndLine: 0, EndColumn: 0},
		diag.CodeUnusableGoTypeOverride,
		fmt.Sprintf("type override for %s: go type %q is unusable: %s", target, written, problem),
	), true
}
