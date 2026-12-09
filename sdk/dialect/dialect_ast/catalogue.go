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

package dialect_ast

import (
	"seagull.sh/seagull/internal/dialect/ast"
)

type (
	// FunctionCatalogue holds a dialect's built-in functions, which the analyser consults
	// beside the functions the catalogue records.
	FunctionCatalogue = ast.FunctionCatalogue

	// TypeCatalogue holds a dialect's built-in type definitions.
	TypeCatalogue = ast.TypeCatalogue

	// FunctionResolution is the result of a dialect's own function resolution, returned by
	// dialect.FunctionResolverPort.ResolveFunctionCall. It lets a dialect type
	// context-dependent or polymorphic functions that the standard overload resolution
	// cannot match.
	FunctionResolution = ast.FunctionResolution

	// PreparedArgument is an operand of a call the server prepares.
	PreparedArgument = ast.PreparedArgument

	// PreparedCall contains the result and input types determined by preparing a call.
	PreparedCall = ast.PreparedCall

	// FunctionPreparation computes the input and result domains for a resolved function from
	// its arguments and its initial result type.
	FunctionPreparation = ast.FunctionPreparation
)
