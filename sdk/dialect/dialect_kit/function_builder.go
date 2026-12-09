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
	"seagull.sh/seagull/sdk/dialect"
)

type (
	// Arg names a single function argument and its SQL type.
	//
	// It is the typed unit accepted by Args, so a malformed argument is a compile error
	// rather than a value silently dropped at registration time. Engines pass their own
	// dialect SQLType values, keeping their type vocabulary engine-local while the
	// registration mechanism is shared.
	Arg = dialectkit.Arg

	// CatalogueBuilder accumulates FunctionSignatures into a FunctionCatalogue.
	//
	// It carries no dialect-specific type vocabulary of its own. A dialect embeds it in its
	// function catalogue builder and hands it the dialect's type table, so Type resolves the
	// dialect's own type names, and the dialect's type shortcuts (such as Integer or Text)
	// are thin methods over Type. Every built-in dialect exposes the same builder shape this
	// way, so a flavour author learns one registration API.
	CatalogueBuilder = dialectkit.CatalogueBuilder
)

// NewCatalogueBuilder returns a CatalogueBuilder with an empty catalogue ready to
// register function signatures into.
//
// Returns *CatalogueBuilder which is ready for registration calls.
func NewCatalogueBuilder() *CatalogueBuilder {
	return dialectkit.NewCatalogueBuilder()
}

// NewTypedCatalogueBuilder returns a CatalogueBuilder whose Type method resolves names
// against the dialect's type table, such as its built-in types merged with any extra
// types, so registrations can name a flavour's own types too.
//
// Takes types (map[string]dialect.SQLType) which is the dialect's type table, and keys
// are matched ignoring case.
//
// Returns *CatalogueBuilder which is ready for registration calls.
func NewTypedCatalogueBuilder(types map[string]dialect.SQLType) *CatalogueBuilder {
	return dialectkit.NewTypedCatalogueBuilder(types)
}
