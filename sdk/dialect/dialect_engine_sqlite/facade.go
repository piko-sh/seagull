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

package dialect_engine_sqlite

import (
	dialectport "seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/sdk/dialect"
)

// Family is the family name the [dialect.Facts] of SQLite report. Tools such as the sgl
// command key their own choices on it, such as which migration backend to use.
const Family = sqlite.Family

// Option is a setting [New] applies to the SQLite dialect.
//
// Options apply in the order given, and each sets a single value, the last one winning.
type Option = sqlite.Option

// New creates the SQLite dialect, named sqlite and in the sqlite family.
//
// An error building the built-in function catalogue does not stop New. The functions that
// decoded are registered, and every statement the dialect replays or analyses reports the
// error.
//
// Takes options (...Option) which set the dialect's name, server release and parser
// limits.
//
// Returns dialect.Dialect which is the configured dialect.
func New(options ...Option) dialect.Dialect {
	return dialectport.Wrap(sqlite.New(options...))
}

// WithName sets the name the dialect reports in its facts. The family stays sqlite, so
// type mappings and drivers keep resolving.
//
// Takes name (string) which is the dialect name to report.
//
// Returns Option which applies the name.
func WithName(name string) Option {
	return sqlite.Options.WithName(name)
}

// WithServerVersion selects the SQLite release used for SQL analysis.
//
// Supported releases are 3.0 and later. From 3.38, the emitter can bind a list through
// json_each when the selected driver supports it. Generator construction and
// dialect_registry.New reject unsupported versions.
//
// Takes version (string) which specifies major[.minor[.patch]], or is empty for 3.54.1.
//
// Returns Option which replaces any earlier version setting.
func WithServerVersion(version string) Option {
	return sqlite.Options.WithServerVersion(version)
}

// WithMaxParseDepth sets how deep a statement may nest, in subqueries, parentheses and
// other recursive constructs, before the parser refuses it.
//
// Deeply nested input could otherwise overflow the goroutine stack with a fatal error
// that no recover can catch. The default, dialect_registry.DefaultMaxParseDepth, leaves
// realistic queries unaffected. Lower it to harden against hostile input or raise it for
// unusually nested generated queries. A statement that nests deeper fails with an error
// wrapping seagull.ErrLimit.
//
// Takes depth (int) which is the maximum nesting depth. A value below 1 keeps the
// default, and one above dialect_registry.MaxParseDepthCeiling is held at the ceiling.
//
// Returns Option which applies the depth cap to the dialect.
func WithMaxParseDepth(depth int) Option {
	return sqlite.Options.WithMaxParseDepth(depth)
}

// WithMaxTokensPerStatement sets how many tokens one statement may hold.
//
// The budget bounds the memory and work an adversarially long statement costs. A script
// is tokenised no further into a statement than the budget, and a statement over it that
// the parser would walk fails with an error wrapping seagull.ErrLimit. The default,
// dialect_registry.DefaultMaxTokensPerStatement, leaves realistic statements unaffected,
// generated SQL with large IN lists included. A statement the parser does not walk, such
// as a large seed INSERT inside a migration, is not refused.
//
// Takes limit (int) which is the maximum token count. A value below 1 keeps the default,
// and one above dialect_registry.MaxTokensPerStatementCeiling is held at the ceiling.
//
// Returns Option which applies the token budget to the dialect.
func WithMaxTokensPerStatement(limit int) Option {
	return sqlite.Options.WithMaxTokensPerStatement(limit)
}
