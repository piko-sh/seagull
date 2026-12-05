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

package resolve

import "seagull.sh/seagull/internal/sqlmodel"

// ParameterHint describes the SQL parameter declaration used during type resolution.
// Number is assigned after the bound placeholders for a standalone sortable input.
type ParameterHint struct {
	// TypeHint is the SQL type as declared, or nil when inferred.
	TypeHint *string

	// Nullable overrides the inferred nullability when set.
	Nullable *bool

	// DefaultValue gives the declared default pagination bound.
	DefaultValue *int

	// MaxValue gives the declared maximum pagination bound.
	MaxValue *int

	// NonNullElements overrides collection element nullability when set.
	NonNullElements *bool

	// Name is the declared parameter name.
	Name string

	// Anchor is the original named placeholder, including when Name renames it.
	Anchor string

	// LookupName preserves the raw directive role used by named parameter lookup.
	LookupName string

	// Columns lists the permitted sortable outputs in declaration order.
	Columns []string

	// Number is the bound placeholder's ordinal.
	Number int

	// Kind identifies the declared parameter behaviour.
	Kind sqlmodel.ParameterDirectiveKind

	// IsOptional makes a parameter nullable when the caller omits it.
	IsOptional bool

	// IsSlice marks a parameter that expands into multiple placeholders.
	IsSlice bool
}
