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

package mysql

// Flavour selects the grammar and type rules of a dialect derived from MySQL. The zero
// value selects the base dialect.
type Flavour struct {
	// JSONArrowsUnavailable records that the engine lacks the -> and ->> JSON operators, so
	// a statement using them is rejected rather than generating SQL the server refuses.
	JSONArrowsUnavailable bool

	// InsertRowAliasUnavailable records that the engine lacks the row alias of INSERT ...
	// VALUES (...) AS alias, so a statement using it is rejected.
	InsertRowAliasUnavailable bool

	// TableStatementUnavailable records that the engine lacks the TABLE name query, so a
	// statement using it is rejected.
	TableStatementUnavailable bool

	// DeleteIndexHints records that the engine takes index hints after the table of a
	// single-table DELETE, as MariaDB does.
	DeleteIndexHints bool

	// CommonTableHintsRefused records that the engine refuses an index hint after a common
	// table expression, as MariaDB does.
	CommonTableHintsRefused bool

	// JSONValueReturningUnavailable records that the engine's JSON_VALUE lacks the RETURNING
	// clause, so a call using it is rejected.
	JSONValueReturningUnavailable bool

	// Sequences records that the engine has sequences, with NEXT VALUE FOR and PREVIOUS
	// VALUE FOR, and the NEXTVAL, LASTVAL and SETVAL functions, whose first argument names a
	// sequence rather than a column.
	Sequences bool

	// OffsetFetch records that the engine takes the standard row limit, OFFSET n ROWS and
	// FETCH {FIRST | NEXT} n ROWS {ONLY | WITH TIES}, beside LIMIT.
	OffsetFetch bool

	// RollupForbidsOrderBy records that the engine refuses ORDER BY on a query grouped WITH
	// ROLLUP, as MariaDB does.
	RollupForbidsOrderBy bool

	// NoRollupFunction refuses GROUP BY ROLLUP, leaving WITH ROLLUP available.
	NoRollupFunction bool

	// CreateOrReplace records that a CREATE of a table, index, database or trigger may say
	// OR REPLACE, replacing an object of the same name.
	CreateOrReplace bool

	// BindParametersAtExecution leaves prepared markers untyped until binding, as MariaDB
	// does.
	BindParametersAtExecution bool

	// FoldNegatedLiterals selects MariaDB's literal and bound constant negation rules.
	FoldNegatedLiterals bool

	// ReferencesNeedColumns records that a foreign key's REFERENCES clause must list the
	// referenced columns, as MariaDB requires.
	ReferencesNeedColumns bool

	// MariaDBColumnDefinitions reads a column definition as MariaDB does. A check is named
	// after its column, the attributes keep MariaDB's order and a REFERENCES clause may
	// follow a CONSTRAINT name.
	MariaDBColumnDefinitions bool

	// NoDropCheck refuses the MySQL ALTER TABLE DROP CHECK clause.
	NoDropCheck bool

	// SubqueryValuesFunctionUnavailable refuses VALUES(column) inside a subquery of ON
	// DUPLICATE KEY UPDATE, as MariaDB does.
	SubqueryValuesFunctionUnavailable bool
}

// WithFlavour sets the underlying grammar and type rules of a derived dialect.
//
// Takes flavour (Flavour) which replaces the entire profile.
//
// Returns Option which installs an immutable copy of the profile.
func WithFlavour(flavour Flavour) Option { return func(s *settings) { s.Flavour = flavour } }
