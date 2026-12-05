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

package timescaledb

import (
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/timescaledb/lexical"
)

// New creates the TimescaleDB dialect with PostgreSQL syntax and TimescaleDB functions,
// types and statement extensions.
//
// Toolkit accessor arrows apply an accessor to the aggregate state. Migration statements
// that TimescaleDB excludes from transactions run outside a transaction.
//
// Takes options (...postgres.Option) which apply after the TimescaleDB wiring and add to
// it, as postgres.Option describes. A caller's extra functions, types, hooks and
// statement extensions join TimescaleDB's rather than replacing them. Use
// postgres.Options.WithMaxTokensPerStatement or postgres.Options.WithMaxParseDepth to
// tune the parser limits.
//
// Returns *postgres.Dialect which is the TimescaleDB dialect.
func New(options ...postgres.Option) *postgres.Dialect {
	return postgres.New(append([]postgres.Option{
		postgres.Options.WithName("timescaledb"),
		postgres.WithLexicalRules(lexical.Rules()),
		postgres.Options.WithExtraTypes(timescaleDBTypes),
		postgres.Options.WithExtraTypes(accessorTypes),
		postgres.Options.WithExtraFunctions(registerTimescaleDBFunctions),
		postgres.WithStatementExtensions(tsExtension{}),
		postgres.WithPostParseHook(timescaleCreateTableHypertableHook),
		postgres.WithAccessorArrows(accessorTypeNames...),
		postgres.Options.BuiltinQueryHooks(),
	}, options...)...)
}
