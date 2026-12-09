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

package dialect_kit

import (
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

type (
	// FunctionSpec stores the parsed signatures in a built-in function catalogue.
	//
	// The text holds one signature per line, in registration order. Blank lines and lines
	// starting with # are ignored. A signature line reads
	//
	// 	name(argument, ...) return-type flag ...
	//
	// where each argument is a type spelling, optionally preceded by the argument's name,
	// and optionally followed by ? when it has a default and may be left out and ! when it
	// must not be NULL, as in round(x decimal, places integer?) decimal. Commas, spaces, ?
	// and ! inside parentheses, square brackets or single quotes belong to the type
	// spelling, so a spelling such as map(text, integer) or decimal(18, 3) needs no quoting.
	// A spelling must not hold a space outside them.
	//
	// null-on-null, never-null and called-on-null override the default NULL behaviour.
	// nulling-argument=N makes a NULL in argument N the only nulling input.
	// empty-text-nulls=N, zero-nulls=N and non-numeric-nulls=N also yield NULL for empty
	// text, zero or nonnumeric text in argument N. These flags use zero-based indexes.
	//
	// aggregate and window mark aggregates and window functions. Window functions require
	// OVER. null-without-values and null-without-finite-values describe when an aggregate
	// returns NULL. variadic=N repeats the final argument and sets the minimum arity.
	// min-arguments=N sets the minimum arity without repeating an argument.
	//
	// returns-set marks a set-returning function. return-type-from=N uses the type of the
	// one-based argument N. modifies-data marks functions that can write data. schema=NAME
	// sets the function schema. added-in=VERSION includes the first supported release.
	// removed-in=VERSION excludes that release and later ones.
	FunctionSpec = dialectkit.FunctionSpec

	// FunctionSpecHooks supplies the dialect's own facts when a FunctionSpec is registered.
	FunctionSpecHooks = dialectkit.FunctionSpecHooks
)

// ParseFunctionSpec decodes a function spec.
//
// A line that does not decode is left out of the result and reported in the error, so the
// caller always gets every signature that did decode. An embedded spec is fixed at build
// time, so a dialect's tests assert that it decodes without error.
//
// Takes source (string) which is the spec text.
//
// Returns *FunctionSpec which holds every signature that decoded, in line order.
// Returns error which joins one error per line that did not decode, or nil.
func ParseFunctionSpec(source string) (*FunctionSpec, error) {
	return dialectkit.ParseFunctionSpec(source)
}
