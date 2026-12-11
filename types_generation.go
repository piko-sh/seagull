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

package seagull

import (
	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlanalysis"
)

// FieldError identifies an invalid setting by its Go field path.
type FieldError = app.FieldError

// CheckTypeOverride checks a type override's target, settings and struct tags.
//
// Each reported problem wraps ErrInvalidConfig. An empty field name marks a problem with
// the whole override, including a nil override.
//
// Takes override (*TypeOverride) which supplies the settings to check.
//
// Returns []*FieldError which lists each problem, or nil when the override is valid.
func CheckTypeOverride(override *TypeOverride) []*FieldError {
	return app.CheckTypeOverride(override)
}

// CheckCustomFunction validates a SQL function declaration.
//
// A nil function causes a panic.
//
// Takes function (*CustomFunction) which supplies the declaration.
//
// Returns []*FieldError which lists problems by field, each wrapping ErrInvalidConfig, or
// is nil on success.
func CheckCustomFunction(function *CustomFunction) []*FieldError {
	return app.CheckCustomFunction(function)
}

// CheckPackageName rejects invalid Go package identifiers and the blank identifier.
//
// Takes name (string) which supplies the proposed package name.
//
// Returns *FieldError which names Package and wraps ErrInvalidConfig, or nil for a valid
// name.
func CheckPackageName(name string) *FieldError {
	return app.CheckPackageName(name)
}

// TypeSlots selects Go types for SQL values and keeps the defaults for unset slots.
type TypeSlots = gomodel.TypeSlots

// Slot selects the Go types for nullable and non-null values in one SQL type category. An
// unset slot keeps the default types.
type Slot = gomodel.TypeSlot

// GoType identifies a named Go type or describes a map, struct or generic instance.
type GoType = gomodel.GoType

// QueryNames configures the optional function that finds query names by SQL text.
type QueryNames = emit.QueryNames

// Interface configures the optional interface that Queries implements with one method per
// generated query.
type Interface = emit.Interface

// JSONTags configures the JSON tags on generated struct fields.
type JSONTags = emit.JSONTags

// JSONCase selects how column names are written in JSON tags.
type JSONCase = emit.JSONCase

// NullabilityOverride sets the collection element nullability of a column or SQL type.
type NullabilityOverride = sqlanalysis.NullabilityOverride
