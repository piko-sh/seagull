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

package dialect_engine_timescaledb

import (
	dialectport "seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/timescaledb"
	"seagull.sh/seagull/sdk/dialect"
)

// Option is a setting [New] applies to the TimescaleDB dialect. It is the PostgreSQL
// dialect's dialect_engine_postgres.Option, so the options of either package apply.
//
// Options apply in the order given, after the settings New makes for TimescaleDB, and
// each sets a single value, the last one winning.
type Option = postgres.Option

// New creates the TimescaleDB dialect as the PostgreSQL dialect named timescaledb, in the
// postgres family, with TimescaleDB's statements, type aliases and functions.
//
// It reads CREATE HYPERTABLE, continuous-aggregate materialised views, ALTER ... SET
// compression bodies, CALL refresh_continuous_aggregate, the policy and
// hypertable-management calls, and the CREATE TABLE foo (...) WITH (tsdb.hypertable, ...)
// form. Statements are split under TimescaleDB's own lexical rules, which add the
// continuous-aggregate statements that cannot run in a transaction. The toolkit's
// accessor arrows, such as stats_agg(x) -> average(), are typed as the accessor's
// function applied to the aggregate state.
//
// Migrations run through the TimescaleDB backend, migrate_backend_timescaledb.New, which
// keeps PostgreSQL's transactions, advisory locks and history tables and runs the
// statements TimescaleDB cannot run in a transaction outside one.
//
// Takes options (...Option) which apply after the TimescaleDB settings, such as
// WithServerVersion, WithSearchPath or the parser limits.
//
// Returns dialect.Dialect which is the TimescaleDB dialect.
func New(options ...Option) dialect.Dialect {
	return dialectport.Wrap(timescaledb.New(options...))
}

// WithName sets the name the dialect reports in its facts.
//
// New names it timescaledb, and a caller's WithName replaces that. The family stays
// postgres, so type mappings and drivers keep resolving.
//
// Takes name (string) which is the dialect name to report.
//
// Returns Option which applies the name.
func WithName(name string) Option {
	return postgres.Options.WithName(name)
}

// WithSearchPath sets the initial schema search order, defaulting to public. Migrations
// create unqualified objects in the first existing schema, and generated names omit
// schemas on the path.
//
// Names follow unquoted identifier rules. "$user" is omitted, and migrations may later
// change the path.
//
// Takes schemas (...string) which are the schemas, in order. None keeps the default.
//
// Returns Option which applies the search path.
func WithSearchPath(schemas ...string) Option {
	return postgres.WithSearchPath(schemas...)
}

// WithServerVersion selects the PostgreSQL release used for SQL analysis.
//
// Supported releases are 15 through 18.x. TimescaleDB uses its PostgreSQL server version.
// All supported releases use the same SQL rules. Generator construction and
// dialect_registry.New reject unsupported versions.
//
// Takes version (string) which specifies major[.minor[.patch]], or is empty for 18.
//
// Returns Option which replaces any earlier version setting.
func WithServerVersion(version string) Option {
	return postgres.Options.WithServerVersion(version)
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
	return postgres.Options.WithMaxParseDepth(depth)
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
	return postgres.Options.WithMaxTokensPerStatement(limit)
}
