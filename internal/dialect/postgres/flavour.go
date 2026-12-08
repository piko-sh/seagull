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

package postgres

import "seagull.sh/seagull/internal/dialect"

// Flavour selects the grammar and type rules of a dialect derived from PostgreSQL. The
// zero value selects the base dialect.
type Flavour struct {
	// CrossDatabaseRelations allows the leading part of a relation to name another database.
	CrossDatabaseRelations bool

	// TableScopedIndexNames permits table-qualified drops and names local to each owner.
	TableScopedIndexNames bool

	// StrictColumnLists refuses a CTE or view column list that names fewer columns than the
	// CTE's or view's query returns.
	StrictColumnLists bool

	// NoGroupingModifiers refuses ROLLUP, CUBE and GROUPING SETS in GROUP BY.
	NoGroupingModifiers bool

	// EmptyKeywordCalls takes keyword functions such as CURRENT_DATE() written with empty
	// parentheses, which PostgreSQL refuses.
	EmptyKeywordCalls bool

	// ViewsOnRename is what renaming a table does to the views that read it.
	ViewsOnRename dialect.ViewDependencyRule

	// ExpressionIndexElements names every expression element of an unnamed index, as
	// CockroachDB does.
	ExpressionIndexElements bool

	// CockroachDBClauses allows the DDL and query clauses only CockroachDB takes, such as
	// LOCALITY and index hints.
	CockroachDBClauses bool

	// SharedObjectNamespace refuses a table, view, sequence or type under a name any other
	// of them holds, as CockroachDB does.
	SharedObjectNamespace bool

	// DistinctOnColumnsOnly matches DISTINCT ON keys to ORDER BY keys only when both are
	// column references.
	DistinctOnColumnsOnly bool

	// AliasNamesSingleColumnFunctions makes the alias of a table function that returns one
	// column name that column, whatever the function calls it.
	AliasNamesSingleColumnFunctions bool

	// DecimalIntegerDivision makes / between two integers return numeric.
	DecimalIntegerDivision bool

	// BuiltinTrigrams gives the engine pg_trgm's % operator between texts without the
	// extension, and none of its other operators, and makes CREATE EXTENSION pg_trgm add no
	// function.
	BuiltinTrigrams bool

	// BuiltinFuzzyMatching makes CREATE EXTENSION fuzzystrmatch add no function, as the
	// engine has the functions built in.
	BuiltinFuzzyMatching bool

	// ImplicitNarrowing passes a wider integer or floating-point argument to a narrower
	// parameter.
	ImplicitNarrowing bool

	// StrictNumericArguments refuses an integer argument for a float or decimal parameter,
	// and a decimal one for a float parameter, unless it is a constant.
	StrictNumericArguments bool

	// InlineIndexElements reads INDEX, UNIQUE INDEX, INVERTED INDEX, VECTOR INDEX and FAMILY
	// elements of a CREATE TABLE as declarations rather than as columns, and the USING HASH
	// and STORING options of a primary key or unique constraint.
	InlineIndexElements bool

	// ComputedColumnShorthand reads AS (expression) STORED or VIRTUAL after a column's type
	// as a computed column.
	ComputedColumnShorthand bool

	// NotVisibleColumns reads NOT VISIBLE on a column as hiding it from SELECT *.
	NotVisibleColumns bool

	// AsOfSystemTime reads AS OF SYSTEM TIME after the FROM clause of a query.
	AsOfSystemTime bool

	// TableCommandAlias takes a bare alias after the table a TABLE command reads, as in
	// TABLE a z, which CockroachDB reads as an alias and PostgreSQL refuses.
	TableCommandAlias bool

	// ParametersTypedFromContext reports that the engine types a parameter from what its
	// place wants.
	ParametersTypedFromContext bool
}

// WithFlavour sets the underlying grammar and type rules of a derived dialect.
//
// Takes flavour (Flavour) which replaces the entire profile.
//
// Returns Option which installs an immutable copy of the profile.
func WithFlavour(flavour Flavour) Option { return func(s *settings) { s.Flavour = flavour } }
