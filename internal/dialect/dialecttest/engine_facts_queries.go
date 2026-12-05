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
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// errorLength bounds the engine error a probe quotes.
const errorLength = 300

// shadowedValue is the value of the alias that shadows id for the first row.
const shadowedValue = 11

const (
	// selectWord starts a SELECT probe.
	selectWord = "SELECT "

	// fromWord introduces the table in a SELECT probe.
	fromWord = " FROM "
)

// noRows is the condition probes add to a query whose rows they do not read.
const noRows = engineWhereClause + unmatchedCondition

// bareAliasFact is a query that names a select-list alias as a whole item of one clause,
// which the engine accepts where Info.SelectAliases lists the clause.
type bareAliasFact struct {
	// query is the query, with %s standing for the fixture's table.
	query string

	// clause is the clause the alias stands in.
	clause ast.Clause
}

// bareAliasFacts holds a query for each clause a select-list alias can stand in whole.
var bareAliasFacts = []bareAliasFact{
	{clause: ast.ClauseWhere, query: "SELECT id AS k FROM %s WHERE k > 0"},
	{clause: ast.ClauseJoinCondition, query: "SELECT a.id AS k FROM %[1]s AS a JOIN %[1]s AS b ON k = b.id"},
	{clause: ast.ClauseGroupBy, query: "SELECT id AS k FROM %s GROUP BY k"},
	{clause: ast.ClauseHaving, query: "SELECT count(*) AS c FROM %s HAVING c > 0"},
	{clause: ast.ClauseOrderBy, query: "SELECT id AS k FROM %s ORDER BY k"},
	{clause: ast.ClauseSelectList, query: "SELECT id AS k, k + 1 AS j FROM %s"},
}

// checkIdentifiers checks Info.IdentifierQuote and Info.Identifiers. A delimited column
// name is read, an unquoted upper-case one matches where the dialect folds or ignores
// case, and a delimited upper-case one matches only where it ignores case.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkIdentifiers(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	info := &fixture.Info
	quote := func(name string) string { return info.IdentifierQuote.Open + name + info.IdentifierQuote.Close }
	foldsOrIgnores := info.Identifiers.Insensitive || info.Identifiers.Unquoted != sqlmodel.IdentifierFoldingNone
	checkQuery(t, fixture, selectWord+quote("id")+fromWord+fixture.Table+noRows, true, "Info.IdentifierQuote")
	checkQuery(t, fixture, "SELECT ID FROM "+fixture.Table+noRows, foldsOrIgnores, "Info.Identifiers folding or ignoring case")
	checkQuery(t, fixture, selectWord+quote("ID")+fromWord+fixture.Table+noRows, info.Identifiers.Insensitive, "Info.Identifiers.Insensitive")
}

// checkCommentsAndPlaceholders checks that a line comment opened by
// Info.Comments.LinePrefix ends at the line's end and that a parameter written in
// Info.Placeholders.Execution binds.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkCommentsAndPlaceholders(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	info := &fixture.Info
	requireUntypedPlaceholders(t, info)
	placeholder := info.Placeholders.Execution.Render(1, info.Placeholders.BoundName("wanted"), "")
	query := "SELECT id FROM " + fixture.Table + " " + info.Comments.LinePrefix + " a note\nWHERE id = " + placeholder + " ORDER BY id"
	if found := selectIdentifiers(t, fixture, query, int64(2)); !slices.Equal(found, []int64{2}) {
		t.Errorf("%q with 2 matched %v, want [2]", query, found)
	}
}

// checkConversions checks that the engine has Info.TextType, Info.ToJSON, the types
// Info.FloatBits names and the functions Info.Filters.JSONPathFunctions names.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkConversions(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	info := &fixture.Info
	var expressions []string
	if info.TextType != "" {
		expressions = append(expressions, "CAST(id AS "+info.TextType+")")
	}
	if info.ToJSON != "" {
		expressions = append(expressions, info.ToJSON+"(label)")
	}
	for _, bits := range []string{info.FloatBits.Single, info.FloatBits.Double} {
		if bits != "" {
			expressions = append(expressions, "CAST(id AS "+bits+")")
		}
	}
	for _, function := range info.Filters.JSONPathFunctions {
		expressions = append(expressions, function+"('{\"a\": 1}', '$.a')")
	}
	if len(expressions) == 0 {
		t.Skip("the Info names no conversion type or function")
	}
	for _, expression := range expressions {
		requireAccepted(t, fixture, selectWord+expression+fromWord+fixture.Table+noRows)
	}
}

// checkImplicitColumns checks that every name in Info.RowIDAliases and Info.SystemColumns
// reads a column of the fixture's table. Each name is its own fact, such as
// Info.SystemColumns.ctid, for EngineFixture.KnownWrong.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkImplicitColumns(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	info := &fixture.Info
	if len(info.RowIDAliases)+len(info.SystemColumns) == 0 {
		t.Skip("the Info names no implicit column")
	}
	for field, names := range map[string][]string{"Info.RowIDAliases.": info.RowIDAliases, "Info.SystemColumns.": info.SystemColumns} {
		for _, name := range names {
			checkQuery(t, fixture, selectWord+name+fromWord+fixture.Table+noRows, true, field+name)
		}
	}
}

// checkSelectAliases checks alias visibility, shadowing and forward references against
// the engine.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkSelectAliases(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	info := &fixture.Info
	for _, fact := range bareAliasFacts {
		if info.SelectAliases.Includes(fact.clause) {
			requireAccepted(t, fixture, fmt.Sprintf(fact.query, fixture.Table))
		}
	}
	for _, fact := range aliasOperandFacts {
		if info.BareSelectAliases.Includes(fact.clause) {
			checkQuery(t, fixture, fmt.Sprintf(fact.query, fixture.Table), false, "Info.BareSelectAliases")
		}
	}
	shadow := fmt.Sprintf("SELECT id + 10 AS id FROM %s WHERE id = %d", fixture.Table, shadowedValue)
	var want []int64
	if info.SelectAliasesShadowColumns {
		want = []int64{shadowedValue}
	}
	if found := selectIdentifiers(t, fixture, shadow); !slices.Equal(found, want) {
		t.Errorf("%s gave %v, want %v as Info.SelectAliasesShadowColumns is %v", shadow, found, want, info.SelectAliasesShadowColumns)
	}
	forward := "SELECT x + 1 AS y, id AS x FROM " + fixture.Table + noRows
	checkQuery(t, fixture, forward, info.ForwardSelectAliases, "Info.ForwardSelectAliases")
}

// checkScopes checks Info.TableNameQualifiers, Info.NullableCorrelatedSubqueries and
// Info.ScalarFunctionsInFrom against the engine.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkScopes(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	info := &fixture.Info
	table := fixture.Table
	checkQuery(t, fixture, selectWord+table+".id FROM "+table+" AS x"+noRows, info.TableNameQualifiers, "Info.TableNameQualifiers")
	checkQuery(t, fixture, "SELECT * FROM abs(1) AS f", info.ScalarFunctionsInFrom, "Info.ScalarFunctionsInFrom")
	correlated := "SELECT o.id, (SELECT count(*) FROM " + table + " AS i WHERE i.id = o.id + 100) AS c FROM " + table + " AS o WHERE o.id = 1"
	counts, err := selectCounts(t, fixture, correlated)
	if err != nil {
		t.Errorf(failedFormat, correlated, err)
		return
	}
	want := []sql.NullInt64{{Int64: 0, Valid: !info.NullableCorrelatedSubqueries}}
	if !slices.Equal(counts, want) {
		t.Errorf("%s gave %v, want %v as Info.NullableCorrelatedSubqueries is %v", correlated, counts, want, info.NullableCorrelatedSubqueries)
	}
}

// checkOrdering checks Info.Ordering. It checks where NULL sorts in an ascending and a
// descending key that names no placement, that NULLS FIRST is written only where the
// dialect has it, and that a SELECT DISTINCT refuses a placement other than the engine's
// own only where the Info says.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkOrdering(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	ordering := fixture.Info.Ordering
	values := "SELECT label AS v FROM " + fixture.Table + " WHERE id = 1 UNION ALL SELECT NULL"
	directions := []struct {
		suffix     string
		nullsFirst bool
	}{
		{suffix: "", nullsFirst: ordering.NullsFirstAscending},
		{suffix: " DESC", nullsFirst: ordering.NullsFirstDescending},
	}
	for _, direction := range directions {
		query := "SELECT v FROM (" + values + ") AS d ORDER BY v" + direction.suffix
		first, err := selectFirstText(t, fixture, query)
		if err != nil {
			t.Errorf(failedFormat, query, err)
			continue
		}
		if first.Valid == direction.nullsFirst {
			t.Errorf("%s gave %v first, but Info.Ordering says NULL sorts first is %v", query, first, direction.nullsFirst)
		}
	}
	placement := " NULLS FIRST"
	if ordering.NullsFirstAscending {
		placement = " NULLS LAST"
	}
	checkQuery(t, fixture, "SELECT v FROM ("+values+") AS d ORDER BY v"+placement, !ordering.NullsByIsNull, "Info.Ordering.NullsByIsNull")
	if ordering.NullsByIsNull {
		return
	}
	distinct := "SELECT DISTINCT v FROM (" + values + ") AS d ORDER BY v" + placement
	checkQuery(t, fixture, distinct, !ordering.DistinctNullsDefaultOnly, "Info.Ordering.DistinctNullsDefaultOnly")
}

// checkColumnLists checks Info.ColumnLists. A CTE column list naming fewer or more
// columns than its query returns, and a derived table's naming fewer, are accepted only
// where the Info says, and a derived table's full list is refused exactly where the Info
// refuses one.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkColumnLists(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	lists := fixture.Info.ColumnLists
	table := fixture.Table
	checkQuery(t, fixture, "WITH c (a) AS (SELECT id, label FROM "+table+") SELECT a FROM c"+noRows, lists.ShortCTE, "Info.ColumnLists.ShortCTE")
	checkQuery(t, fixture, "WITH c (a, b, z) AS (SELECT id, label FROM "+table+") SELECT a FROM c"+noRows, lists.SurplusCTE,
		"Info.ColumnLists.SurplusCTE")
	checkQuery(t, fixture, "SELECT a FROM (SELECT id, label FROM "+table+") AS d (a)"+noRows, lists.ShortDerived, "Info.ColumnLists.ShortDerived")
	checkQuery(t, fixture, "SELECT a FROM (SELECT id FROM "+table+") AS d (a)"+noRows, !lists.NoDerivedLists, "Info.ColumnLists.NoDerivedLists")
}

// checkReturning checks Info.Returning, where an INSERT, UPDATE and DELETE with RETURNING
// are accepted exactly where the Info lists them. The row the INSERT adds is removed
// again.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkReturning(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	returning := fixture.Info.Returning
	table := fixture.Table
	insert := "INSERT INTO " + table + " (id, label) VALUES (4, 'four') RETURNING id"
	inserted := queryError(t, fixture, insert) == nil
	reportAcceptance(t, fixture, insert, inserted, returning&ast.DataChangeInsert != 0, "Info.Returning")
	checkQuery(t, fixture, "UPDATE "+table+" SET label = label WHERE id = 4 RETURNING id", returning&ast.DataChangeUpdate != 0, "Info.Returning")
	deleteStatement := "DELETE FROM " + table + " WHERE id = 4 RETURNING id"
	deleted := queryError(t, fixture, deleteStatement) == nil
	reportAcceptance(t, fixture, deleteStatement, deleted, returning&ast.DataChangeDelete != 0, "Info.Returning")
	if inserted && !deleted {
		requireExecuted(t, fixture, "DELETE FROM "+table+" WHERE id = 4")
	}
}

// checkMaxParameters checks that the engine binds Info.MaxParameters parameters in one
// statement.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
func checkMaxParameters(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	info := &fixture.Info
	if info.MaxParameters <= 0 {
		t.Skip("the Info sets no parameter limit")
	}
	requireUntypedPlaceholders(t, info)
	placeholders := make([]string, info.MaxParameters)
	arguments := make([]any, info.MaxParameters)
	for index := range placeholders {
		placeholders[index] = info.Placeholders.Execution.Render(index+1, info.Placeholders.BoundName(fmt.Sprintf("p%d", index+1)), "")
		arguments[index] = int64(1)
	}
	query := "SELECT count(*) FROM " + fixture.Table + " WHERE id IN (" + strings.Join(placeholders, ", ") + ")"
	var count int64
	if err := fixture.Database.QueryRowContext(t.Context(), query, arguments...).Scan(&count); err != nil {
		t.Errorf("a query binding Info.MaxParameters (%d) parameters failed: %v", info.MaxParameters, truncated(err))
		return
	}
	if count != 1 {
		t.Errorf("a query binding Info.MaxParameters (%d) parameters counted %d rows, want 1", info.MaxParameters, count)
	}
}

// truncated shortens an engine's error, which may quote a long statement.
//
// Takes err (error) which is the error.
//
// Returns string which is at most errorLength bytes of its message.
func truncated(err error) string {
	message := err.Error()
	if len(message) <= errorLength {
		return message
	}
	return message[:errorLength] + "..."
}

// requireUntypedPlaceholders skips the test for a dialect whose executed placeholder
// carries the parameter's type, as ClickHouse's {name:Type} does, since binding one needs
// the engine's type name and a named argument.
//
// Takes t (*testing.T) which is skipped.
// Takes info (*dialect.Info) which supplies the placeholder form.
func requireUntypedPlaceholders(t *testing.T, info *dialect.Info) {
	t.Helper()

	if info.Placeholders.Execution.TypeSeparator != "" {
		t.Skip("the executed placeholder carries a type, which binding needs the engine's type name for")
	}
}

// checkQuery runs a query and reports whether the engine's acceptance differs from want.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the known disagreements.
// Takes query (string) which is the query.
// Takes want (bool) which is true when the Info says the engine accepts it.
// Takes fact (string) which names the Info fact.
func checkQuery(t *testing.T, fixture *EngineFixture, query string, want bool, fact string) {
	t.Helper()

	reportAcceptance(t, fixture, query, queryError(t, fixture, query) == nil, want, fact)
}

// reportAcceptance reports whether the engine's acceptance of a statement differs from
// want, unless the fixture records the fact as known to be wrong, when it reports an
// agreement instead.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the known disagreements.
// Takes statement (string) which is the statement.
// Takes accepted (bool) which is true when the engine ran it.
// Takes want (bool) which is true when the Info says the engine accepts it.
// Takes fact (string) which names the Info fact.
func reportAcceptance(t *testing.T, fixture *EngineFixture, statement string, accepted, want bool, fact string) {
	t.Helper()

	reason, known := fixture.KnownWrong[fact]
	switch {
	case known && accepted != want:
		t.Logf("%s is known to be wrong (%s): the engine accepting %s is %v", fact, reason, statement, accepted)
	case known:
		t.Errorf("%s is listed in EngineFixture.KnownWrong, but the engine now agrees with it on %s; remove the entry", fact, statement)
	case accepted != want:
		t.Errorf("%s says the engine accepting %s is %v, but the engine's answer is %v", fact, statement, want, accepted)
	}
}

// requireExecuted runs a statement, reporting a failure.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes statement (string) which is the statement.
func requireExecuted(t *testing.T, fixture *EngineFixture, statement string) {
	t.Helper()

	if _, err := fixture.Database.ExecContext(t.Context(), statement); err != nil {
		t.Errorf(failedFormat, statement, err)
	}
}

// queryError runs a query and reads its rows.
//
// Takes t (*testing.T) which supplies the context.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes query (string) which is the query.
// Takes arguments (...any) which are its arguments.
//
// Returns error which is the engine's refusal, or nil.
func queryError(t *testing.T, fixture *EngineFixture, query string, arguments ...any) error {
	t.Helper()

	rows, err := fixture.Database.QueryContext(t.Context(), query, arguments...)
	if err != nil {
		return err
	}
	defer closeRows(t, rows)
	for rows.Next() {
		continue
	}
	return rows.Err()
}

// selectCounts runs a query whose columns are an identifier and a nullable count. The
// identifier keeps ClickHouse from refusing a correlated subquery as the only item.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes query (string) which is the query.
//
// Returns []sql.NullInt64 which holds the counts in the order the rows arrive.
// Returns error when the engine rejects the query or a row cannot be read.
func selectCounts(t *testing.T, fixture *EngineFixture, query string) ([]sql.NullInt64, error) {
	t.Helper()

	rows, err := fixture.Database.QueryContext(t.Context(), query)
	if err != nil {
		return nil, err
	}
	defer closeRows(t, rows)
	var counts []sql.NullInt64
	for rows.Next() {
		var identifier int64
		var count sql.NullInt64
		if err := rows.Scan(&identifier, &count); err != nil {
			return nil, err
		}
		counts = append(counts, count)
	}
	return counts, rows.Err()
}

// selectFirstText runs a query whose one column is nullable text and returns its first
// value.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes query (string) which is the query.
//
// Returns sql.NullString which is the first row's value.
// Returns error when the engine rejects the query, a row cannot be read or none came.
func selectFirstText(t *testing.T, fixture *EngineFixture, query string) (sql.NullString, error) {
	t.Helper()

	rows, err := fixture.Database.QueryContext(t.Context(), query)
	if err != nil {
		return sql.NullString{}, err
	}
	defer closeRows(t, rows)
	if !rows.Next() {
		return sql.NullString{}, errors.Join(errNoRow, rows.Err())
	}
	var value sql.NullString
	if err := rows.Scan(&value); err != nil {
		return sql.NullString{}, err
	}
	return value, nil
}
