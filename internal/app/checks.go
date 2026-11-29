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
	"fmt"

	"seagull.sh/seagull/internal/catalogue"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/pipeline"
	"seagull.sh/seagull/internal/preset"
	"seagull.sh/seagull/internal/sqlmodel"
)

// FieldError reports one setting the generator refuses, named by its Go field, so a front
// end can report it under its own key.
type FieldError = fault.FieldError

// CheckCustomFunction reports every field of a custom function declaration that New would
// refuse, named by its CustomFunction field, such as Nullable or Arguments[1].
//
// Takes function (*sqlmodel.CustomFunctionConfig) which is the declaration.
//
// Returns []*FieldError which holds one problem per field, each wrapping
// ErrInvalidConfig, or nil when the declaration is usable.
func CheckCustomFunction(function *sqlmodel.CustomFunctionConfig) []*FieldError {
	return catalogue.CustomFunctionProblems(function)
}

// JSONCases lists the values JSONTags.Case accepts besides JSONCaseAsWritten, the empty
// default.
//
// Returns []JSONCase which is a copy the caller may change.
func JSONCases() []JSONCase {
	return preset.JSONCases()
}

// CheckPackageName rejects names that are invalid Go identifiers or the blank identifier.
//
// Takes name (string) which is the package name.
//
// Returns *FieldError which names the Input field Package and wraps ErrInvalidConfig, or
// nil when the name is usable.
func CheckPackageName(name string) *FieldError {
	if preset.IsDeclarableName(name) {
		return nil
	}
	return &FieldError{Err: fault.ErrInvalidConfig, Field: "Package", Rule: fmt.Sprintf("%q must be a Go identifier other than the blank identifier", name)}
}

// CheckTypeOverride checks the target and settings of one Go type override.
//
// Takes override (*gotypes.TypeOverride) which supplies the type override to validate.
//
// Returns []*FieldError naming each problem for the front end.
func CheckTypeOverride(override *gotypes.TypeOverride) []*FieldError {
	return pipeline.TypeOverrideProblems(override)
}
