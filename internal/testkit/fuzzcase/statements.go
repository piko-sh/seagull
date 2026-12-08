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

package fuzzcase

import (
	"slices"
	"strconv"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

// statementShapeStart is the first family of statement forms whose acceptance a server
// once disagreed with Seagull on.
const statementShapeStart = valueShapeStart + valueShapeCount

const (
	// shapeInsertJoin inserts the rows of a join, written bare, after a WITH clause or in
	// parentheses.
	shapeInsertJoin = statementShapeStart + iota

	// shapeUpsertExcluded upserts a row whose update reads the conflicting row inside
	// subqueries, through excluded or MySQL's row alias.
	shapeUpsertExcluded

	// shapeCreateTableAs creates a table from a query that binds a parameter.
	shapeCreateTableAs

	// shapeTableQuery reads a table with the TABLE name shorthand.
	shapeTableQuery
)

// statementShapeCount is the number of statement form families.
const statementShapeCount = len(statementFeatures)

// insertJoinForms counts the ways the inserted join is written.
const insertJoinForms = 3

// statementCopyTable names the table a CREATE TABLE ... AS statement creates.
const statementCopyTable = "fuzz_copy"

// statementFeatures names the statement form families in shape order.
var statementFeatures = [...]string{"insert-join", "upsert-excluded", "create-table-as", "table-query"}

// upsertEngines lists the engines whose upsert the model writes.
//
// DuckDB is left out because it refuses a subquery anywhere in the DO UPDATE action.
var upsertEngines = []string{
	engineprofile.SQLite, engineprofile.Postgres, engineprofile.TimescaleDB, engineprofile.CockroachDB,
	engineprofile.MySQL, engineprofile.MariaDB,
}

// tableQueryEngines lists the engines with the TABLE name shorthand.
var tableQueryEngines = []string{
	engineprofile.Postgres, engineprofile.TimescaleDB, engineprofile.CockroachDB, engineprofile.DuckDB, engineprofile.MySQL,
}

// parameterWriter writes the model's two integer parameters as placeholders or literals,
// recording the values the placeholders bind.
type parameterWriter struct {
	// seen records the parameters already bound by number.
	seen map[int]bool

	// engine names the engine.
	engine string

	// values holds the two parameter values.
	values []int64

	// bindings holds the bound values in binding order.
	bindings []int64

	// occurrences holds the value at every placeholder.
	occurrences []int64
}

// statementFamily reports whether the model is a statement form family.
//
// Returns bool which is false for a grammar input and the other families.
func (m Model) statementFamily() bool {
	return m.at(0) == Version && m.Shape >= statementShapeStart
}

// Counted reports whether the count oracle applies to the model's query, which it does
// not for a TABLE query, since Seagull writes no count for one.
//
// Returns bool which is false for the TABLE query family.
func (m Model) Counted() bool {
	return !m.statementFamily() || m.Shape != shapeTableQuery
}

// statementMigrations returns the schema a statement form family adds to the fixture.
//
// Returns []string which holds the unique key an upsert needs, or nothing.
func (m Model) statementMigrations() []string {
	if !m.statementFamily() || m.Shape != shapeUpsertExcluded {
		return nil
	}
	return []string{"CREATE UNIQUE INDEX fuzz_items_key ON fuzz_items (id);"}
}

// statementQuery renders a statement form family with independent literal and placeholder
// writers.
//
// Returns Query which binds the model's integer parameters.
func (m Model) statementQuery() Query {
	writer := m.newParameterWriter()
	sql, columns, writes := m.statementBody(writer.parameter)
	reference, _, _ := m.statementBody(writer.literal)
	header := "-- sgl.query(name: FuzzQuery, command: exec)\n"
	if !writes {
		header = "-- sgl.query(name: FuzzQuery, command: many)\n"
	}
	snapshot := ""
	if m.Shape == shapeCreateTableAs {
		snapshot = "SELECT id, score FROM " + statementCopyTable
	}
	return Query{SQL: header + sql + ";", Reference: reference, CountReference: reference, Values: integerValues(writer.bindings),
		Occurrences: integerValues(writer.occurrences), Columns: columns, Writes: writes, Ordered: false, Snapshot: snapshot}
}

// statementBody writes one statement form family.
//
// Takes parameter (func(int) string) which writes a logical parameter.
//
// Returns string which is the statement.
// Returns int which is its output width.
// Returns bool which reports a data change.
func (m Model) statementBody(parameter func(int) string) (string, int, bool) {
	switch m.Shape {
	case shapeUpsertExcluded:
		return m.upsertBody(parameter), 0, true
	case shapeCreateTableAs:
		return "CREATE TABLE " + statementCopyTable + " AS SELECT i.id, i.score FROM fuzz_items i WHERE i.id > " + parameter(0), 0, true
	case shapeTableQuery:
		return "TABLE fuzz_peers", 2, false
	default:
		return m.insertJoinBody(parameter), 0, true
	}
}

// insertJoinBody writes an INSERT of the rows of a join.
//
// Takes parameter (func(int) string) which writes a logical parameter.
//
// Returns string which is the statement.
func (m Model) insertJoinBody(parameter func(int) string) string {
	const target = "INSERT INTO fuzz_items (id, score, category) "
	const query = "SELECT p.id + 100, p.score, i.category FROM fuzz_peers p JOIN fuzz_items i ON i.id = p.id WHERE p.id > "
	switch int(m.at(extendedWidthByte)) % insertJoinForms {
	case 1:
		return target + "WITH chosen AS (SELECT id, score FROM fuzz_peers WHERE id > " + parameter(0) +
			") SELECT c.id + 100, c.score, i.category FROM chosen c JOIN fuzz_items i ON i.id = c.id"
	case 2:
		if m.Engine != engineprofile.SQLite {
			return target + "(" + query + parameter(0) + ")"
		}
	}
	return target + query + parameter(0)
}

// upsertBody writes an upsert whose update reads the conflicting row in subqueries.
//
// MariaDB has no row alias and refuses VALUES(column) inside a subquery there, so its
// subquery reads only the peers.
//
// Takes parameter (func(int) string) which writes a logical parameter.
//
// Returns string which is the statement.
func (m Model) upsertBody(parameter func(int) string) string {
	insert := "INSERT INTO fuzz_items (id, score, category) VALUES (" + parameter(0) + ", " + parameter(1) + ", 0)"
	switch m.Engine {
	case engineprofile.MySQL:
		return insert + " AS new ON DUPLICATE KEY UPDATE score = new.score + (SELECT COUNT(*) FROM fuzz_peers p WHERE p.id <= new.id)"
	case engineprofile.MariaDB:
		return insert + " ON DUPLICATE KEY UPDATE score = VALUES(score) + (SELECT COUNT(*) FROM fuzz_peers p)"
	default:
		return insert + " ON CONFLICT (id) DO UPDATE SET score = excluded.score + (SELECT COUNT(*) FROM fuzz_peers p WHERE p.id <= excluded.id)" +
			" WHERE excluded.id IN (SELECT q.id FROM fuzz_peers q)"
	}
}

// newParameterWriter makes a writer for the model's two integer parameters.
//
// Returns *parameterWriter which writes them.
func (m Model) newParameterWriter() *parameterWriter {
	values := []int64{int64(m.at(valueByte)%parameterRange) - seedLower, int64(m.at(valueByte+1)%parameterRange) + 2}
	return &parameterWriter{seen: map[int]bool{}, engine: m.Engine, values: values, bindings: nil, occurrences: nil}
}

// parameter writes a placeholder for a logical parameter.
//
// Takes index (int) which selects the parameter.
//
// Returns string which is the engine's placeholder.
func (writer *parameterWriter) parameter(index int) string {
	value := writer.values[index]
	writer.occurrences = append(writer.occurrences, value)
	if engineprofile.InFamily(writer.engine, engineprofile.MySQL) {
		writer.bindings = append(writer.bindings, value)
		return "?"
	}
	if !writer.seen[index] {
		writer.seen[index] = true
		writer.bindings = append(writer.bindings, value)
	}
	return integerPlaceholder(writer.engine, index+1)
}

// literal writes a logical parameter's value.
//
// Takes index (int) which selects the parameter.
//
// Returns string which is the value.
func (writer *parameterWriter) literal(index int) string {
	return strconv.FormatInt(writer.values[index], 10)
}

// supportsStatementShape reports whether an engine runs a statement form family.
//
// Takes engine (string) which names the engine.
// Takes shape (int) which is the family.
//
// Returns bool which is true when the engine and Seagull both take the form.
func supportsStatementShape(engine string, shape int) bool {
	switch shape {
	case shapeUpsertExcluded:
		return slices.Contains(upsertEngines, engine)
	case shapeCreateTableAs:
		return engine != engineprofile.ClickHouse
	case shapeTableQuery:
		return slices.Contains(tableQueryEngines, engine)
	default:
		return shape == shapeInsertJoin
	}
}

// statementSeeds covers every supported statement form family with empty and populated
// tables, conflicting and fresh keys, and each way of writing the inserted join.
//
// Takes engine (string) which selects the supported families.
//
// Returns [][]byte which holds the seeds.
func statementSeeds(engine string) [][]byte {
	var seeds [][]byte
	for shape := statementShapeStart; shape < statementShapeStart+statementShapeCount; shape++ {
		if !supportsShape(engine, shape) {
			continue
		}
		for _, rows := range []byte{0, maxRows} {
			for form := range byte(insertJoinForms) {
				seeds = append(seeds, []byte{Version, byte(shape), 0, rows, seedLower + 1, seedUpper, 1, 1, form})
			}
		}
	}
	return seeds
}
