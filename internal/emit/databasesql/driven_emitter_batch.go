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

package databasesql

import (
	"go/ast"
	"slices"

	"seagull.sh/seagull/internal/bindorder"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/emit/internal/multirow"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// bulkLeadNone sends a batch's rows only as multi-row INSERT statements.
	bulkLeadNone bulkLead = iota

	// bulkLeadDuckDBAppender appends a plain INSERT's rows through DuckDB's appender, as
	// appendsThroughDuckDB says.
	bulkLeadDuckDBAppender

	// bulkLeadClickHouseBatch writes a plain INSERT's rows through clickhouse-go's batch
	// insert, as batchesThroughClickHouse says.
	bulkLeadClickHouseBatch
)

// statementFunctions lists the functions that report on the statement before the one that
// calls them.
var statementFunctions = []string{"CHANGES", "TOTAL_CHANGES", "LAST_INSERT_ROWID", "LAST_INSERT_ID", "ROW_COUNT", "FOUND_ROWS"}

// bulkLead is how a driver sends every row of a batch at once when the method owns its
// connection, before the multi-row INSERT statements a method falls back to.
type bulkLead uint8

// bulkRows is what a bulk path reads of a query's VALUES row.
type bulkRows struct {
	// spec says how the multi-row statements are run.
	spec *multirow.Spec

	// row is the VALUES row's template.
	row emitkit.Row

	// chunk is how many rows one multi-row statement carries.
	chunk int
}

// bulk selects the driver's preferred INSERT path for batch and copyfrom queries.
//
// The fallback repeats the VALUES row within the dialect and driver bind limits.
//
// Returns gogen.BulkStrategy which holds the paths.
func (s *sqlDriver) bulk() gogen.BulkStrategy {
	commands := []sqlmodel.QueryCommand{sqlmodel.QueryCommandBatch, sqlmodel.QueryCommandCopyFrom}
	var strategy gogen.BulkStrategy
	switch s.profile.bulkLead {
	case bulkLeadDuckDBAppender:
		strategy = append(strategy, gogen.BulkPath{
			Name: "duckdb appender", Commands: commands, Statement: gogen.BulkStatementRepeatsRow,
			Eligible: func(query *gogen.Query) bool { return s.duckDBTarget(query) != nil },
			Method:   s.appendingMethod,
		})
	case bulkLeadClickHouseBatch:
		strategy = append(strategy, gogen.BulkPath{
			Name: "clickhouse batch insert", Commands: commands, Statement: gogen.BulkStatementRepeatsRow,
			Eligible: func(query *gogen.Query) bool { return s.clickHouseColumns(query) != nil },
			Method:   s.batchingMethod,
		})
	case bulkLeadNone:
	}
	return append(strategy, gogen.BulkPath{
		Name: "multi-row insert", Commands: commands, Statement: gogen.BulkStatementRepeatsRow, Eligible: nil,
		Method: func(query *gogen.Query) (ast.Decl, error) { return s.multiRowMethod(query, nil) },
	})
}

// bulkRows reads a query's VALUES row for a bulk path. Queries with clauses after VALUES
// run once per row to preserve upsert behaviour when keys repeat, unless the engine
// applies the rows of one statement in turn.
//
// Takes query (*gogen.Query) which is the query being generated.
//
// Returns bulkRows which holds the spec, the row and the chunk.
// Returns error when the query's VALUES row cannot be repeated.
func (s *sqlDriver) bulkRows(query *gogen.Query) (bulkRows, error) {
	perRow := s.runsEachRow(query)
	spec := &multirow.Spec{
		Bind: func(access ast.Expr, parameter *sqlmodel.QueryParameter, name ast.Expr) ast.Expr {
			return query.Bind(query.Binding(parameter, gogen.BindValue), access, name)
		},
		Columns:    s.bulkColumns,
		Vocabulary: s.vocabulary,
		Connection: sqlConnection,
		Limit:      batchLimit(s.dialect, s.profile),
		Counted:    bindorder.CountsPlaceholders(s.dialect, query.Renderer.Form),
		Static:     s.profile.upsertsRowByRow && !perRow,
		PerRow:     perRow,
		Lead:       nil,
	}
	row, err := emitkit.RowTemplateWrapped(query.Analysed, query.Renderer, query.ParameterWraps)
	if err != nil {
		return bulkRows{}, err
	}
	return bulkRows{spec: spec, row: row, chunk: chunkRows(spec.Limit, len(row.Arguments))}, nil
}

// runsEachRow reports whether a batch runs one statement for each row.
//
// A clause after the VALUES row, such as an upsert, may meet one key twice in a batch. It
// can share a statement only when the engine applies the rows in turn. An expression that
// reads a table or the outcome of the statement before it sees another state when the
// rows share a statement, so it keeps a statement for each row too.
//
// Takes query (*gogen.Query) which is the query being generated.
//
// Returns bool which is true when each row needs its own statement.
func (s *sqlDriver) runsEachRow(query *gogen.Query) bool {
	rules := &s.dialect.Lexical
	if query.Analysed.Command != sqlmodel.QueryCommandBatch || !emitkit.ClausesAfterValues(query.Analysed, rules) {
		return false
	}
	return !s.profile.upsertsRowByRow || readsBetweenRows(sqllex.SignificantTokens(*rules, query.Analysed.SQL))
}

// readsBetweenRows reports whether a statement holds an expression whose value depends on
// what earlier statements wrote. That is a subquery, a table named as the list of an IN,
// or a call without arguments of a function in statementFunctions.
//
// Takes tokens ([]sqllex.Token) which are the statement's significant tokens.
//
// Returns bool which is true when it holds one.
func readsBetweenRows(tokens []sqllex.Token) bool {
	follows := func(index int, raw string) bool { return index < len(tokens) && tokens[index].Raw == raw }
	for index, token := range tokens {
		switch {
		case token.IsWord("SELECT"), token.IsWord("TABLE"):
			return true
		case token.IsWord("IN") && !follows(index+1, "("):
			return true
		case follows(index+1, "(") && follows(index+2, ")") && slices.ContainsFunc(statementFunctions, token.IsWord):
			return true
		}
	}
	return false
}

// duckDBTarget returns the table and columns a plain INSERT appends to through DuckDB's
// appender, or nil when the query's rows cannot be appended.
//
// Takes query (*gogen.Query) which is the query.
//
// Returns *appendTarget which names the table and columns, or nil.
func (s *sqlDriver) duckDBTarget(query *gogen.Query) *appendTarget {
	rows, err := s.bulkRows(query)
	if err != nil {
		return nil
	}
	return s.appendsThroughDuckDB(query, &rows.row, rows.spec.PerRow)
}

// clickHouseColumns returns the parameter of each column a plain INSERT writes through
// clickhouse-go's batch insert, or nil when the query's rows cannot be batched.
//
// Takes query (*gogen.Query) which is the query.
//
// Returns []int which holds the parameter of each column, or nil.
func (s *sqlDriver) clickHouseColumns(query *gogen.Query) []int {
	rows, err := s.bulkRows(query)
	if err != nil {
		return nil
	}
	return batchesThroughClickHouse(query, &rows.row, rows.spec.PerRow)
}

// appendingMethod builds a method that appends a plain INSERT's rows through DuckDB's
// appender when it owns its connection, and runs multi-row INSERT statements otherwise.
//
// Takes query (*gogen.Query) which is the query being generated.
//
// Returns ast.Decl which is the method declaration.
// Returns error when the query's VALUES row cannot be repeated.
func (s *sqlDriver) appendingMethod(query *gogen.Query) (ast.Decl, error) {
	rows, err := s.bulkRows(query)
	if err != nil {
		return nil, err
	}
	s.appendsDuckDB = true
	target := s.appendsThroughDuckDB(query, &rows.row, rows.spec.PerRow)
	return s.multiRowMethod(query, func() ast.Stmt { return s.appendingStatement(query, &rows.row, target, rows.chunk) })
}

// batchingMethod builds a method that writes a plain INSERT's rows through
// clickhouse-go's batch insert when it owns its connection, and runs multi-row INSERT
// statements otherwise.
//
// Takes query (*gogen.Query) which is the query being generated.
//
// Returns ast.Decl which is the method declaration.
// Returns error when the query's VALUES row cannot be repeated.
func (s *sqlDriver) batchingMethod(query *gogen.Query) (ast.Decl, error) {
	rows, err := s.bulkRows(query)
	if err != nil {
		return nil, err
	}
	s.batchesClickHouse = true
	columns := batchesThroughClickHouse(query, &rows.row, rows.spec.PerRow)
	return s.multiRowMethod(query, func() ast.Stmt { return s.batchingStatement(query, columns, rows.chunk) })
}

// multiRowMethod builds a method that runs multi-row INSERT statements after a lead
// statement.
//
// Takes query (*gogen.Query) which is the query being generated.
// Takes lead (func() ast.Stmt) which builds the statement the method runs first, or is
// nil.
//
// Returns ast.Decl which is the method declaration.
// Returns error when the query's VALUES row cannot be repeated.
func (s *sqlDriver) multiRowMethod(query *gogen.Query, lead func() ast.Stmt) (ast.Decl, error) {
	rows, err := s.bulkRows(query)
	if err != nil {
		return nil, err
	}
	rows.spec.Lead = lead
	method, err := multirow.Method(query, rows.spec)
	if err != nil {
		return nil, err
	}
	return method, nil
}

// batchLimit returns the most arguments one multi-row batch statement binds. That is the
// dialect's limit, lowered to the driver's own where it has one.
//
// Takes info (*dialect.Facts) which describes the dialect.
// Takes profile (*driverProfile) which is the driver's profile.
//
// Returns int which is the limit.
func batchLimit(info *dialect.Facts, profile *driverProfile) int {
	limit := maxParameters(info)
	if profile.maxBatchParameters > 0 {
		limit = min(limit, profile.maxBatchParameters)
	}
	return limit
}
