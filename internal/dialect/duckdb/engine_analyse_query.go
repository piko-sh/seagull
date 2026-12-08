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

package duckdb

import (
	"context"
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// createTableQueryWords lists the words that open the query of a CREATE TABLE ... AS.
var createTableQueryWords = []string{keywordSELECT, keywordWITH, keywordVALUES, keywordTABLE, keywordFROM}

// AnalyseQuery analyses a DuckDB DML statement and requires all tokens to be consumed.
//
// A malformed statement returns a syntax error, and a statement exceeding the token
// budget is rejected before parsing, whether or not it is one the analyser reads. A panic
// while the statement is analysed, such as a parser bug or a panicking hook, fails the
// statement, because it is returned as a dialectkit.PanicError, and its stack is logged
// once at Warn through the context's logger. It returns the context's cause once ctx is
// done, and the parser's walk stops with it. The analysis records what an INSERT does
// with a row that conflicts, from its ON CONFLICT clause or its OR REPLACE or OR IGNORE,
// and ast.ConflictActionNone for a statement with neither.
//
// Takes catalogue (*sqlmodel.Catalogue) which supplies the schema objects available to
// the query.
// Takes statement (ast.ParsedStatement) which is the DML statement to analyse.
//
// Returns analysis (*ast.RawQueryAnalysis) which describes the statement structure.
// Returns error when the statement was parsed by another dialect, the statement is
// malformed or over the token budget, the analyser panics, the context is cancelled, or
// the built-in function catalogue did not decode.
func (engine *Dialect) AnalyseQuery(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	statement ast.ParsedStatement,
) (analysis *ast.RawQueryAnalysis, err error) {
	defer func() { dialectkit.Recover(ctx, "duckdb: analyse query", recover(), &analysis, &err) }()

	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return nil, ctxErr
	}
	parsed, ok := statement.Raw.(*parsedStatement)
	if !ok {
		return nil, fmt.Errorf("%w: %T", dialect.ErrForeignStatement, statement.Raw)
	}
	if engine.initErr != nil {
		return nil, engine.initErr
	}

	if parsed.overBudget {
		return nil, dialectkit.TokenBudgetExceeded(engine.settings.Limits.TokensPerStatement())
	}

	analyser, queryStart := statementAnalyser(parsed)
	if analyser == nil {
		return analysePassThrough(parsed)
	}

	if budgetErr := engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, engine.settings.Limits.TokensPerStatement()); budgetErr != nil {
		return nil, budgetErr
	}

	statementParser := engine.newStatementParser(dialectkit.WalkGuard(ctx, len(parsed.tokens)), parsed)
	statementParser.catalogue = catalogue
	statementParser.spans = dialectkit.NewSpanRecorder(statement.Location)
	statementParser.Position = queryStart

	analysis, err = analyser(statementParser)
	if err == nil {
		err = statementParser.requireEnd()
	}
	if syntaxErr := statementParser.syntaxError(); syntaxErr != nil {
		return nil, syntaxErr
	}
	if err != nil {
		return nil, err
	}
	if statementParser.statement.unmodelled != nil {
		return nil, statementParser.statement.unmodelled
	}
	if matcherErr := rejectProjectedColumnsMatcher(analysis); matcherErr != nil {
		return nil, matcherErr
	}
	resolveStructFieldReferences(analysis, nil, catalogue)
	engine.recordStatementSpans(statementParser, analysis, parsed, statement)
	analysis.Warnings = statementParser.statement.sortedWarnings()
	return withConflictActionRecorded(analysis), nil
}

// typeTableMacroColumns types the columns of a table macro whose body projects plain
// columns of the catalogue's tables, such as AS TABLE SELECT species, kg FROM landings,
// from those columns, so they are not left untyped.
//
// A column the body computes keeps the type the catalogue recorded for it. A column of a
// table the body outer-joins may be NULL.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the tables.
// Takes signature (*sqlmodel.Function) which is the macro, with its body.
// Takes columns ([]ast.ScopedColumn) which are the columns the catalogue recorded.
//
// Returns []ast.ScopedColumn which holds the columns, typed where the body allows.
func (engine *Dialect) typeTableMacroColumns(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	signature *sqlmodel.Function,
	columns []ast.ScopedColumn,
) []ast.ScopedColumn {
	if signature.BodySQL == "" {
		return columns
	}
	analysis := engine.analyseMacroBody(ctx, catalogue, signature.BodySQL)
	if analysis == nil || len(analysis.OutputColumns) != len(columns) {
		return columns
	}
	scope := newQueryScope(nil, analysis.FromTables, analysis.JoinClauses)
	outerJoined := false
	for _, join := range analysis.JoinClauses {
		outerJoined = outerJoined || join.Kind.Nullable != 0
	}
	for index, output := range analysis.OutputColumns {
		if output.Expression != nil || output.IsStar || output.ColumnName == "" {
			continue
		}
		reference := &ast.ColumnRefExpression{TableAlias: output.TableAlias, ColumnName: output.ColumnName, Span: ast.Span{}}
		if found := findCatalogueColumn(catalogue, reference, scope); found != nil {
			columns[index].SQLType = found.SQLType
			columns[index].Nullable = found.Nullable || outerJoined
		}
	}
	return columns
}

// analyseMacroBody analyses a table macro's body against the catalogue. The walk stops
// with the context's cause once ctx is done or the walk stops advancing, as
// dialectkit.WalkGuard describes.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the tables.
// Takes body (string) which is the body's SQL.
//
// Returns *ast.RawQueryAnalysis which is the body's analysis, or nil when the body is not
// one well-formed query.
func (engine *Dialect) analyseMacroBody(ctx context.Context, catalogue *sqlmodel.Catalogue, body string) *ast.RawQueryAnalysis {
	statements, err := engine.lexStatements(ctx, body)
	if err != nil || len(statements) != 1 || statements[0].OverBudget {
		return nil
	}
	tokens := statements[0].Tokens
	statementParser := engine.newBodyParser(dialectkit.WalkGuard(ctx, len(tokens)), tokens, body)
	statementParser.catalogue = catalogue
	_, analysis, err := statementParser.analyseNestedQuery(tokens)
	if err != nil || statementParser.syntaxError() != nil {
		return nil
	}
	return analysis
}

// analysePassThrough checks a statement that DuckDB runs without a DML analyser.
//
// Takes parsed (*parsedStatement) which holds the classified tokens.
//
// Returns *ast.RawQueryAnalysis which holds the analysis of an accepted statement.
// Returns error when the statement is unrecognised or contains an unbound parameter.
func analysePassThrough(parsed *parsedStatement) (*ast.RawQueryAnalysis, error) {
	if unrecognised := unrecognisedStatement(parsed); unrecognised != nil {
		return nil, unrecognised
	}
	if unbound := unboundParameter(parsed); unbound != nil {
		return nil, unbound
	}
	return withConflictActionRecorded(&ast.RawQueryAnalysis{}), nil
}

// unboundParameter refuses a parameter in a statement Seagull runs without analysing,
// such as SET or COPY, which the generated code could not bind.
//
// Takes parsed (*parsedStatement) which is the statement.
//
// Returns error which is a dialectkit.ParseError at the first parameter, or nil when the
// statement holds none.
func unboundParameter(parsed *parsedStatement) error {
	for _, candidate := range parsed.tokens {
		if isParameterToken(candidate.Kind) {
			return dialectkit.UnboundParameterError(candidate, parsed.tokens[0].Keyword(tokenIdentifier), "")
		}
	}
	return nil
}

// unrecognisedStatement reports a statement Seagull has no analyser for whose first word
// starts no statement DuckDB runs, such as a misspelt SELECT, so the query fails rather
// than passing as a statement with nothing to analyse.
//
// A statement DuckDB runs that has nothing for the analyser to read, such as SET, PRAGMA
// or a DDL statement, is accepted.
//
// Takes parsed (*parsedStatement) which is the statement.
//
// Returns error which is a dialectkit.ParseError at the first token, or nil when the
// statement is one DuckDB runs.
func unrecognisedStatement(parsed *parsedStatement) error {
	if parsed.kind != statementKindUnknown || len(parsed.tokens) == 0 {
		return nil
	}
	first := parsed.tokens[0]
	if _, known := statementVerbs[first.Keyword(tokenIdentifier)]; known {
		return nil
	}
	return dialectkit.NewParseError(first, "expected a statement DuckDB runs, such as SELECT, INSERT, UPDATE or DELETE")
}

// rejectProjectedColumnsMatcher reports a COLUMNS(...) matcher in a select list, where it
// stands for a set of columns chosen when the query runs, which the generator cannot
// list, so a generated row would not match what the query returns.
//
// In a WHERE or other clause it expands to one condition per column and is accepted.
//
// Takes analysis (*ast.RawQueryAnalysis) which is the analysed query.
//
// Returns error which is a dialectkit.ParseError at the matcher, or nil when there is
// none.
func rejectProjectedColumnsMatcher(analysis *ast.RawQueryAnalysis) error {
	call := dialectkit.FindProjectionCall(analysis, columnsMatcher)
	if call == nil {
		return nil
	}
	return &dialectkit.ParseError{
		Token:    call.FunctionName,
		Message:  "COLUMNS(...) in a select list is not supported: the generator cannot list the columns it matches; name the columns instead",
		Position: call.Span.Start,
	}
}

// holdsQuery reports whether a statement holds a SELECT, FROM, VALUES, PIVOT or UNPIVOT
// query outside any parentheses.
//
// Takes tokens ([]token) which are the statement's tokens.
//
// Returns bool which is true when it does.
func holdsQuery(tokens []token) bool {
	depth := 0
	for index := range tokens {
		if tokens[index].Kind == tokenLeftParen {
			depth++
			continue
		}
		if tokens[index].Kind == tokenRightParen {
			depth--
			continue
		}
		if _, query := queryWords[tokens[index].Keyword(tokenIdentifier)]; query && depth == 0 {
			return true
		}
	}
	return false
}

// withConflictActionRecorded records that a statement whose analysis says nothing of
// conflicting rows has no conflict clause, since DuckDB writes one only on an INSERT,
// which records its own.
//
// Takes analysis (*ast.RawQueryAnalysis) which is the statement's analysis.
//
// Returns *ast.RawQueryAnalysis which is the analysis, its conflict action recorded.
func withConflictActionRecorded(analysis *ast.RawQueryAnalysis) *ast.RawQueryAnalysis {
	if analysis.ConflictAction == ast.ConflictActionUnrecorded {
		analysis.ConflictAction = ast.ConflictActionNone
	}
	return analysis
}

// analyseCreateTableQuery analyses the query of a CREATE TABLE ... AS statement, so the
// parameters the query binds are typed as a SELECT's are.
//
// The statement returns no rows and writes the table it creates, so the analysis has no
// output columns and is not read-only.
//
// Returns *ast.RawQueryAnalysis which describes the query's parameters and reads.
// Returns error when the query fails to parse.
func (p *parser) analyseCreateTableQuery() (*ast.RawQueryAnalysis, error) {
	analysis, err := p.analyseSelect()
	if err != nil {
		return nil, err
	}
	analysis.OutputColumns = nil
	analysis.ReadOnly = false
	p.spans.Discard()
	return analysis, nil
}

// statementAnalyser picks the analyser for a statement, which for CREATE TABLE ... AS is
// the analyser of the query that fills the table.
//
// Takes parsed (*parsedStatement) which is the statement.
//
// Returns dmlAnalyser which analyses the statement, or nil when the statement has nothing
// to analyse.
// Returns int which indexes the token the walk starts at.
func statementAnalyser(parsed *parsedStatement) (dmlAnalyser, int) {
	if int(parsed.kind) < len(dmlAnalysers) && dmlAnalysers[parsed.kind] != nil {
		return dmlAnalysers[parsed.kind], 0
	}
	if parsed.kind != statementKindCreateTable {
		return nil, 0
	}
	queryStart := createTableQueryStart(parsed.tokens)
	if queryStart == 0 {
		return nil, 0
	}
	return (*parser).analyseCreateTableQuery, queryStart
}

// createTableQueryStart finds the query a CREATE TABLE ... AS statement fills its table
// from.
//
// Takes tokens ([]token) which are the statement's tokens.
//
// Returns int which indexes the query's first token, or 0 when the table is not filled
// from a query.
func createTableQueryStart(tokens []token) int {
	start := dialectkit.CreateTableQueryStart(tokens, tokenIdentifier, tokenLeftParen, tokenRightParen, false)
	if start < 0 {
		return 0
	}
	first := tokens[start]
	if first.Kind == tokenLeftParen || slices.Contains(createTableQueryWords, first.Keyword(tokenIdentifier)) {
		return start
	}
	return 0
}
