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

package app

import (
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/preset"
)

const (
	// JSONCaseAsWritten writes each json tag name as the column is named.
	JSONCaseAsWritten = emit.JSONCaseAsWritten

	// JSONCaseSnake writes each json tag name in snake case, such as created_at.
	JSONCaseSnake = emit.JSONCaseSnake

	// JSONCaseCamel writes each json tag name in lower camel case, such as createdAt.
	JSONCaseCamel = emit.JSONCaseCamel

	// JSONCasePascal writes each json tag name in upper camel case, such as CreatedAt.
	JSONCasePascal = emit.JSONCasePascal
)

// Preset configures the shared vocabulary and generated Go code.
type Preset = preset.Preset

// Directives configures recognised prefixes and diagnostics for aliases.
type Directives = preset.Directives

// TypeSlots selects Go types for SQL values that need custom representations or driver
// support. A zero slot keeps the default type.
type TypeSlots = gomodel.TypeSlots

// Slot names the Go types one category of SQL values maps to, for NOT NULL and nullable
// values. The zero value keeps the default.
type Slot = gomodel.TypeSlot

// GoType names a Go type by its import path and its name, such as {Package:
// "github.com/google/uuid", Name: "UUID"} or {Name: "*int64"} for a built-in type, for
// the NOT NULL and nullable halves of a Slot.
type GoType = gomodel.GoType

// QueryNames controls the optional generated file holding a function that maps a query's
// SQL text to its name, for labelling telemetry.
type QueryNames = emit.QueryNames

// Interface controls the optional generated interface listing the method of every query,
// which Queries implements.
type Interface = emit.Interface

// JSONTags shapes the json tags of generated fields.
type JSONTags = emit.JSONTags

// JSONCase is the case style the names in json tags are written in, one of
// JSONCaseAsWritten, JSONCaseSnake, JSONCaseCamel or JSONCasePascal.
type JSONCase = emit.JSONCase

// DefaultPreset returns Seagull's default configuration for directives and generated Go
// code.
//
// It uses the sgl prefix, built-in type mappings and the standard generated-file header.
// Query-name lookup generation is disabled by default.
//
// Returns Preset which is a fresh copy of the default preset.
func DefaultPreset() Preset {
	return preset.Default()
}
