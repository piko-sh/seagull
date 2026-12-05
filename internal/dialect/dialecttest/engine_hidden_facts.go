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

package dialecttest

import (
	"strings"
	"testing"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

// checkHiddenColumns checks that hidden columns have the reported types and are absent
// from SELECT *.
//
// It is skipped when the fixture gives no dialect or no migration, or the dialect gives
// the table no hidden column.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database, its table and the dialect.
func checkHiddenColumns(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	if dialect.Unwrap(fixture.Dialect) == nil || strings.TrimSpace(fixture.Migration) == "" {
		t.Skip("the fixture gives no dialect or no migration to read the table's columns from")
	}
	columns := migratedColumns(t, fixture)
	visible := 0
	for index := range columns {
		column := &columns[index]
		if !column.Hidden || column.WriteOnly {
			visible++
			continue
		}
		checkHiddenColumn(t, fixture, column)
	}
	if visible == len(columns) {
		t.Skip("the dialect gives the fixture's table no hidden column")
	}
	if got := len(selectedTypes(t, fixture, selectWord+"*"+fromWord+fixture.Table+noRows)); got != visible {
		t.Errorf("SELECT * from %s returns %d columns, but the dialect leaves %d of them visible", fixture.Table, got, visible)
	}
}

// migratedColumns reads the columns the fixture's migration gives its table, as the
// dialect reads them.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the dialect and the migration.
//
// Returns []sqlmodel.Column which holds the columns.
func migratedColumns(t *testing.T, fixture *EngineFixture) []sqlmodel.Column {
	t.Helper()

	port := dialect.Unwrap(fixture.Dialect)
	statements, err := port.ParseStatements(t.Context(), fixture.Migration)
	if err != nil || len(statements) != 1 {
		t.Fatalf("parsing the migration %q: %d statements, %v", fixture.Migration, len(statements), err)
	}
	mutation, err := port.ApplyDDL(t.Context(), nil, statements[0])
	if err != nil || mutation == nil {
		t.Fatalf("reading the migration %q: %v", fixture.Migration, err)
	}
	created := mutation.CreatedTable()
	if created == nil {
		t.Fatalf("migration %q did not declare a table", fixture.Migration)
	}
	return created.Columns
}

// checkHiddenColumn checks one hidden column. The engine reads it, and the type it
// reports normalises to the column's category and engine name.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the dialect.
// Takes column (*sqlmodel.Column) which is the hidden column.
func checkHiddenColumn(t *testing.T, fixture *EngineFixture, column *sqlmodel.Column) {
	t.Helper()

	query := selectWord + column.Name + fromWord + fixture.Table + noRows
	types := selectedTypes(t, fixture, query)
	if len(types) != 1 {
		t.Errorf("the dialect gives %s the hidden column %s, but the engine does not read it", fixture.Table, column.Name)
		return
	}
	reported := fixture.Dialect.NormaliseTypeName(types[0])
	if reported.Category != column.SQLType.Category || reported.EngineName != column.SQLType.EngineName {
		t.Errorf("the hidden column %s of %s is %s %s, but the engine reports %s, which is %s %s", column.Name, fixture.Table,
			column.SQLType.Category, column.SQLType.EngineName, types[0], reported.Category, reported.EngineName)
	}
}

// selectedTypes runs a query and returns the database type names of its columns.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes query (string) which is the query.
//
// Returns []string which holds the type names, or nil when the engine refuses the query.
func selectedTypes(t *testing.T, fixture *EngineFixture, query string) []string {
	t.Helper()

	rows, err := fixture.Database.QueryContext(t.Context(), query)
	if err != nil {
		return nil
	}
	defer closeRows(t, rows)
	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(columnTypes))
	for _, columnType := range columnTypes {
		names = append(names, columnType.DatabaseTypeName())
	}
	for rows.Next() {
		continue
	}
	if rows.Err() != nil {
		return nil
	}
	return names
}

// RunHiddenColumnFacts checks the hidden columns the fixture's dialect gives its table
// against the engine, as RunEngineFacts does for the fixture's own table. A suite runs it
// over tables whose hidden columns differ, such as tables of each ClickHouse engine.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database, the table, its migration
// and the dialect. The table need hold no rows.
func RunHiddenColumnFacts(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	checkHiddenColumns(t, fixture)
}
