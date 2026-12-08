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

package fuzzaccept

import (
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

const (
	// featureConflict needs INSERT ... ON CONFLICT.
	featureConflict feature = 1 << iota

	// featureDuplicate needs INSERT ... ON DUPLICATE KEY UPDATE.
	featureDuplicate

	// featureRowAlias needs a row alias after VALUES.
	featureRowAlias

	// featureInsertReturning needs INSERT ... RETURNING.
	featureInsertReturning

	// featureDeleteReturning needs DELETE ... RETURNING.
	featureDeleteReturning

	// featureTable needs the TABLE name shorthand.
	featureTable

	// featureDefaultValues needs INSERT ... DEFAULT VALUES.
	featureDefaultValues

	// featureUpdateFrom needs UPDATE ... FROM.
	featureUpdateFrom

	// featureDeleteUsing needs DELETE ... USING.
	featureDeleteUsing

	// featureJoinedWrites needs the multiple-table UPDATE and DELETE forms.
	featureJoinedWrites

	// featureWrites needs UPDATE and DELETE statements.
	featureWrites

	// featureParenthesisedSource needs a parenthesised INSERT query.
	featureParenthesisedSource

	// featureInsertAlias needs an alias on the INSERT target.
	featureInsertAlias

	// featureSettings needs a ClickHouse SETTINGS clause.
	featureSettings
)

// engineMarker stands for the table engine clause a ClickHouse CREATE TABLE needs.
const engineMarker = "@engine"

// postgresFeatures lists the forms of the PostgreSQL family.
const postgresFeatures = featureConflict | featureInsertReturning | featureDeleteReturning | featureTable | featureDefaultValues |
	featureUpdateFrom | featureDeleteUsing | featureWrites | featureParenthesisedSource | featureInsertAlias

// feature is a set of SQL forms a seed needs.
type feature uint32

// seedTemplate is one seed statement before its engine fills it in.
type seedTemplate struct {
	// template is the statement, with ?i and ?s for parameters.
	template string

	// needs lists the forms the statement uses.
	needs feature

	// rows reports a statement that returns rows.
	rows bool
}

// seedStatement is one starting statement of the fuzzer.
type seedStatement struct {
	// tokens holds the statement's tokens.
	tokens []token

	// rows reports a statement that returns rows.
	rows bool
}

// engineFeatures lists the forms each engine supports.
var engineFeatures = map[string]feature{
	engineprofile.SQLite: featureConflict | featureInsertReturning | featureDeleteReturning | featureDefaultValues |
		featureUpdateFrom | featureWrites | featureInsertAlias,
	engineprofile.Postgres:    postgresFeatures,
	engineprofile.TimescaleDB: postgresFeatures,
	engineprofile.CockroachDB: postgresFeatures,
	engineprofile.DuckDB: featureConflict | featureInsertReturning | featureDeleteReturning | featureTable | featureDefaultValues |
		featureUpdateFrom | featureDeleteUsing | featureWrites | featureParenthesisedSource | featureInsertAlias,
	engineprofile.MySQL: featureDuplicate | featureRowAlias | featureTable | featureJoinedWrites | featureWrites |
		featureParenthesisedSource,
	engineprofile.MariaDB: featureDuplicate | featureInsertReturning | featureDeleteReturning | featureJoinedWrites |
		featureWrites | featureParenthesisedSource,
	engineprofile.ClickHouse: featureParenthesisedSource | featureSettings,
}

// seedTemplates lists the seed statements in a fixed order, so a saved input keeps its
// seed.
//
// A new seed goes at the end.
var seedTemplates = []seedTemplate{
	{template: "INSERT INTO c (id, v) VALUES (?i, ?s)", needs: 0, rows: false},
	{template: "INSERT INTO c VALUES (1, 'x'), (2, 'y')", needs: 0, rows: false},
	{template: "INSERT INTO c (id, v) SELECT a.id, a.v FROM a JOIN b ON b.a_id = a.id WHERE a.id > ?i", needs: 0, rows: false},
	{template: "INSERT INTO c WITH x AS (SELECT a.id, a.v FROM a) SELECT x.id, x.v FROM x", needs: 0, rows: false},
	{template: "INSERT INTO c (id, v) (SELECT a.id, a.v FROM a WHERE a.id = ?i)", needs: featureParenthesisedSource, rows: false},
	{template: "INSERT INTO c (id, v) VALUES (?i, ?s) ON CONFLICT (id) DO UPDATE SET v = excluded.v WHERE excluded.id IN (SELECT k.id FROM k)",
		needs: featureConflict, rows: false},
	{template: "INSERT INTO c (id, v) VALUES (?i, ?s) ON CONFLICT (id) DO UPDATE SET v = (SELECT a.v FROM a WHERE a.id = excluded.id)",
		needs: featureConflict, rows: false},
	{template: "INSERT INTO c (id, v) VALUES (?i, ?s) ON CONFLICT DO NOTHING", needs: featureConflict, rows: false},
	{template: "INSERT INTO c AS z (id, v) VALUES (?i, ?s) ON CONFLICT (id) DO UPDATE SET v = z.v || excluded.v",
		needs: featureConflict | featureInsertAlias, rows: false},
	{template: "INSERT INTO c (id, v) VALUES (?i, ?s) ON DUPLICATE KEY UPDATE v = VALUES(v)", needs: featureDuplicate, rows: false},
	{template: "INSERT INTO c (id, v) VALUES (?i, ?s) AS new ON DUPLICATE KEY UPDATE v = (SELECT a.v FROM a WHERE a.id = new.id)",
		needs: featureRowAlias, rows: false},
	{template: "INSERT INTO c (id, v) VALUES (?i, ?s) RETURNING id, v", needs: featureInsertReturning, rows: true},
	{template: "INSERT INTO c TABLE a", needs: featureTable, rows: false},
	{template: "INSERT INTO c DEFAULT VALUES", needs: featureDefaultValues, rows: false},
	{template: "INSERT INTO c (id, v) SETTINGS max_threads = 1 VALUES (1, 'x')", needs: featureSettings, rows: false},
	{template: "INSERT INTO TABLE c SELECT a.id, a.v FROM a", needs: featureSettings, rows: false},
	{template: "UPDATE c SET v = ?s WHERE c.id = ?i", needs: featureWrites, rows: false},
	{template: "UPDATE c AS z SET v = ?s WHERE z.id IN (SELECT k.id FROM k)", needs: featureWrites, rows: false},
	{template: "UPDATE c SET v = a.v FROM a WHERE a.id = c.id", needs: featureUpdateFrom, rows: false},
	{template: "UPDATE c JOIN a ON a.id = c.id SET c.v = a.v WHERE c.id > ?i", needs: featureJoinedWrites, rows: false},
	{template: "DELETE FROM c WHERE c.id = ?i", needs: featureWrites, rows: false},
	{template: "DELETE FROM c AS z WHERE z.id IN (SELECT k.id FROM k)", needs: featureWrites, rows: false},
	{template: "DELETE FROM c USING a WHERE a.id = c.id", needs: featureDeleteUsing, rows: false},
	{template: "DELETE c FROM c JOIN a ON a.id = c.id WHERE a.v = ?s", needs: featureJoinedWrites, rows: false},
	{template: "DELETE FROM c WHERE c.id = ?i RETURNING id", needs: featureDeleteReturning, rows: true},
	{template: "TABLE a", needs: featureTable, rows: true},
	{template: "TABLE a UNION TABLE c", needs: featureTable, rows: true},
	{template: "SELECT a.id FROM a WHERE a.id IN (TABLE k)", needs: featureTable, rows: true},
	{template: "WITH x AS (TABLE a) SELECT x.id FROM x", needs: featureTable, rows: true},
	{template: "SELECT * FROM a WHERE a.id = ?i", needs: 0, rows: true},
	{template: "SELECT a.id, b.id FROM a JOIN b ON b.a_id = a.id WHERE a.v = ?s", needs: 0, rows: true},
	{template: "CREATE TABLE t" + engineMarker + " AS SELECT a.id, a.v FROM a WHERE a.id > ?i", needs: 0, rows: false},
	{template: "CREATE TABLE t" + engineMarker + " AS SELECT a.id FROM a JOIN b ON b.a_id = a.id", needs: 0, rows: false},
	{template: "CREATE TABLE t AS TABLE a", needs: featureTable, rows: false},
	{template: "CREATE VIEW w AS SELECT a.id FROM a WHERE a.id > 1", needs: 0, rows: false},
	{template: "CREATE VIEW w AS SELECT a.id, b.a_id FROM a JOIN b ON b.a_id = a.id", needs: 0, rows: false},
	{template: "INSERT INTO c (* EXCEPT v) SELECT 1", needs: featureSettings, rows: false},
	{template: "INSERT INTO c (id, v) VALUES (?i, ?s) ON DUPLICATE KEY UPDATE v = (SELECT a.v FROM a WHERE a.id = VALUES(id))",
		needs: featureDuplicate, rows: false},
}

// truthTable lists the statements whose acceptance was checked against every server when
// the INSERT and TABLE forms were fixed.
//
// They seed every engine, valid or not.
var truthTable = []string{
	"INSERT INTO c", "INSERT INTO c VALUES", "INSERT INTO c () VALUES ()", "INSERT INTO c VALUES (1, 'x') garbage",
	"INSERT INTO c (id VALUES (1)", "INSERT INTO c (id,) VALUES (1)", "INSERT INTO c (id, v) VALUES (1, 'x'),",
	"INSERT INTO c (id, v) VALUES (1, 'x') (2, 'y')", "INSERT c VALUES (1, 'x')", "INSERT INTO c (id, v)", "INSERT INTO c SELECT",
	"INSERT INTO c VALUES (1, 'x') ON", "INSERT INTO c TABLE a", "INSERT INTO c FORMAT Values (1, 'x')",
	"INSERT INTO c (id, v) (SELECT 1, 'x')", "INSERT INTO c VALUES (1, 'x')", "TABLE a", "TABLE a UNION TABLE b",
	"WITH x AS (TABLE a) SELECT x.id FROM x", "SELECT a.id FROM a WHERE a.id IN (TABLE k)",
	"INSERT INTO c SELECT a.id, a.v FROM a JOIN b ON b.a_id = a.id", "INSERT INTO c WITH x AS (SELECT id, v FROM a) SELECT x.id, x.v FROM x JOIN b ON b.a_id = x.id",
	"INSERT INTO c (SELECT a.id, a.v FROM a JOIN b ON b.a_id = a.id)", "INSERT INTO TABLE c SELECT a.id, a.v FROM a JOIN b ON b.a_id = a.id",
	"CREATE TABLE t" + engineMarker + " AS SELECT a.id FROM a WHERE a.v = ?s", "CREATE VIEW w AS SELECT a.id FROM a WHERE a.v = ?s",
}

// schemaTables lists the columns of each table the seeds read, in order.
var schemaTables = map[string][]string{"a": {"id", "v"}, "b": {"id", "a_id"}, "c": {"id", "v"}, "k": {"id"}}

// schemaOrder lists the tables in creation order.
var schemaOrder = []string{"a", "b", "c", "k"}

// seedsFor lists the starting statements for an engine, in a fixed order.
//
// Takes engine (string) which names the engine.
//
// Returns []seedStatement which holds the seeds the engine supports, then the truth
// table.
func seedsFor(engine string) []seedStatement {
	supported, known := engineFeatures[engine]
	if !known {
		return nil
	}
	seeds := make([]seedStatement, 0, len(seedTemplates)+len(truthTable))
	for _, template := range seedTemplates {
		if template.needs&supported == template.needs {
			seeds = append(seeds, newSeed(engine, template.template, template.rows))
		}
	}
	for _, statement := range truthTable {
		seeds = append(seeds, newSeed(engine, statement, startsRows(statement)))
	}
	return seeds
}

// newSeed fills in an engine's table clause and tokenises a template.
//
// Takes engine (string) which names the engine.
// Takes template (string) which is the statement.
// Takes rows (bool) which reports a statement that returns rows.
//
// Returns seedStatement which holds the tokens.
func newSeed(engine, template string, rows bool) seedStatement {
	clause := ""
	if engine == engineprofile.ClickHouse {
		clause = " ENGINE = Memory"
	}
	return seedStatement{tokens: tokenise(strings.ReplaceAll(template, engineMarker, clause)), rows: rows}
}

// startsRows reports whether a statement is a query that returns rows.
//
// Takes statement (string) which is the statement.
//
// Returns bool which is true for SELECT, TABLE and WITH queries.
func startsRows(statement string) bool {
	first, _, _ := strings.Cut(statement, " ")
	switch strings.ToUpper(first) {
	case "SELECT", "TABLE", "WITH":
		return true
	default:
		return false
	}
}

// Schema returns the statements that create the tables the seeds read.
//
// Takes engine (string) which names the engine.
//
// Returns []string which holds one CREATE TABLE per table.
func Schema(engine string) []string {
	statements := make([]string, 0, len(schemaOrder))
	for _, table := range schemaOrder {
		columns := make([]string, 0, len(schemaTables[table]))
		for index, column := range schemaTables[table] {
			columns = append(columns, column+" "+columnType(engine, column == "v", index == 0))
		}
		suffix := ""
		if engine == engineprofile.ClickHouse {
			suffix = " ENGINE = MergeTree ORDER BY id"
		}
		statements = append(statements, fmt.Sprintf("CREATE TABLE %s (%s)%s", table, strings.Join(columns, ", "), suffix))
	}
	return statements
}

// columnType spells a column's type for an engine.
//
// Takes engine (string) which names the engine.
// Takes textual (bool) which selects a text column.
// Takes key (bool) which makes the column the primary key.
//
// Returns string which is the type and any key constraint.
func columnType(engine string, textual, key bool) string {
	if engine == engineprofile.ClickHouse {
		if textual {
			return "String"
		}
		return "Int64"
	}
	spelling := "BIGINT"
	switch {
	case textual && engineprofile.InFamily(engine, engineprofile.MySQL):
		spelling = "VARCHAR(64)"
	case textual:
		spelling = "TEXT"
	case engine == engineprofile.SQLite:
		spelling = "INTEGER"
	}
	if key {
		spelling += " PRIMARY KEY"
	}
	return spelling
}
