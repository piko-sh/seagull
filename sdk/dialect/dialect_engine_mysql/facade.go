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

package dialect_engine_mysql

import (
	dialectport "seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/sdk/dialect"
)

// Family is the family name the [dialect.Facts] of MySQL, and of the flavour built on it,
// MariaDB, report. Tools such as the sgl command key their own choices on it, such as
// which migration backend to use.
const Family = mysql.Family

// Option is a setting [New] applies to the MySQL dialect, and the option type of the
// flavour built on it, dialect_engine_mariadb.
//
// Options apply in the order given, and each sets a single value, the last one winning.
type Option = mysql.Option

// New creates the MySQL dialect, named mysql and in the mysql family. For MariaDB use
// dialect_engine_mariadb.
//
// Takes options (...Option) which set the dialect's name, server release, quoting mode,
// RETURNING support and parser limits.
//
// Returns dialect.Dialect which is the configured dialect.
func New(options ...Option) dialect.Dialect {
	return dialectport.Wrap(mysql.New(options...))
}

// WithName sets the name the dialect reports in its facts. The family stays mysql, so
// type mappings and drivers keep resolving.
//
// Takes name (string) which is the dialect name to report.
//
// Returns Option which applies the name.
func WithName(name string) Option {
	return mysql.Options.WithName(name)
}

// WithANSIQuotes sets whether the server runs with ANSI_QUOTES in its sql_mode.
//
// MySQL's and MariaDB's default mode reads "..." as a string, as in CONCAT(a, ":", b), so
// the dialect does too unless this option turns ANSI_QUOTES on, which reads "..." as a
// quoted identifier, as standard SQL does. The lexical rules in the dialect's facts then
// read it so too. Give migrate_backend_mysql.WithANSIQuotes the same value, so migrations
// split as the dialect reads them.
//
// Takes enabled (bool) which records whether the mode holds ANSI_QUOTES.
//
// Returns Option which applies the mode.
func WithANSIQuotes(enabled bool) Option {
	return mysql.WithANSIQuotes(enabled)
}

// WithReturning sets the statements that accept a RETURNING clause, replacing any set
// before. By default the set is empty, as MySQL accepts the clause on no statement, and a
// server that accepts it on some, as MariaDB does on INSERT and DELETE, names them.
//
// Takes statements (dialect.DataChange) which is the set of statements, or zero for none.
//
// Returns Option which installs the set on a dialect.
func WithReturning(statements dialect.DataChange) Option {
	return mysql.WithReturning(statements)
}

// WithServerVersion selects the MySQL release used for SQL analysis.
//
// Supported releases are 8.4 through 9.x. MySQL 8.x ignores inline REFERENCES with a
// warning, accepts MD5, SHA and SHA1, and permits EXTERNAL and LIBRARY as identifiers.
// MySQL 9.x uses the 9.7 rules. Generator construction and dialect_registry.New reject
// unsupported versions.
//
// Takes version (string) which specifies major[.minor[.patch]], or is empty for 9.7.4.
//
// Returns Option which replaces any earlier version setting.
func WithServerVersion(version string) Option {
	return mysql.Options.WithServerVersion(version)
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
	return mysql.Options.WithMaxParseDepth(depth)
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
	return mysql.Options.WithMaxTokensPerStatement(limit)
}
