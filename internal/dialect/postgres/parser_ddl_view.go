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

import (
	"errors"
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// viewBodyEnding names the clause that may end a statement defined by a query.
type viewBodyEnding int

const (
	// viewEndsWithCheckOption allows WITH [CASCADED | LOCAL] CHECK OPTION, as CREATE VIEW
	// does.
	viewEndsWithCheckOption viewBodyEnding = iota

	// viewEndsWithData allows WITH [NO] DATA, as CREATE MATERIALIZED VIEW and CREATE TABLE
	// ... AS do.
	viewEndsWithData
)

// parseAlterView parses an ALTER VIEW or ALTER MATERIALIZED VIEW statement. RENAME TO,
// SET SCHEMA and RENAME COLUMN change the catalogue, and any other action, such as OWNER
// TO or SET (...), leaves it as it is.
//
// Returns *ast.SchemaChange which describes the change, or nil when the action changes
// nothing the catalogue holds.
// Returns error when a name fails to parse.
func (p *parser) parseAlterView() (*ast.SchemaChange, error) {
	if err := p.requireKeyword("ALTER"); err != nil {
		return nil, err
	}
	p.MatchKeyword(keywordMATERIALIZED)
	if err := p.requireKeyword(keywordVIEW); err != nil {
		return nil, err
	}
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	schema, viewName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}
	var mutation *ast.SchemaChange
	switch {
	case p.MatchKeyword("RENAME"):
		mutation, err = p.parseAlterTableRename(schema, viewName)
	case p.IsKeyword(keywordSET) && (p.Peek().IsKeyword(tokenIdentifier, keywordSCHEMA) || p.Peek().Kind == tokenLeftParen):
		p.Advance()
		mutation, err = p.parseAlterTableSet(schema, viewName)
	default:
		p.skipAlterActions(alterViewActions...)
	}
	if mutation != nil {
		mutation.SetAlterTableTarget(ifExists, false)
	}
	return mutation, err
}

// alterViewActions lists the words that open the ALTER VIEW and ALTER MATERIALIZED VIEW
// actions the catalogue does not follow, such as OWNER TO, ALTER COLUMN, RESET (...), SET
// TABLESPACE, CLUSTER ON and DEPENDS ON EXTENSION.
var alterViewActions = []string{"OWNER", keywordALTER, "RESET", keywordSET, "CLUSTER", "DEPENDS", "NO"}

// parseCreateView parses a CREATE [MATERIALIZED] VIEW statement, which holds its name, an
// optional column list, the USING, WITH (...) and TABLESPACE clauses that may come before
// AS, and the query after AS, which gives the view its columns.
//
// Returns *ast.SchemaChange which describes the view mutation.
// Returns error when the view name, column list or a clause fails to parse, AS is
// missing, or the query is malformed.
func (p *parser) parseCreateView() (*ast.SchemaChange, error) {
	orReplace, materialized, ifNotExists, err := p.parseCreateViewHead()
	if err != nil {
		return nil, err
	}

	schema, viewName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}

	var explicitColumnNames []string
	if p.Current().Kind == tokenLeftParen {
		names, listError := p.parsePostgresColumnList()
		if listError != nil {
			return nil, listError
		}
		explicitColumnNames = names
	}

	view := ast.NewCreateView(sqlmodel.TableName{Schema: schema, Name: viewName})
	view.IfNotExists = ifNotExists
	view.Replaces = orReplace
	view.IndexScope = p.indexNameScope()
	mutation := ast.NewSchemaChange(view)
	if materialized {
		view.Kind = sqlmodel.ViewMaterialized
	}

	if err := p.skipStorageClauses(); err != nil {
		return nil, err
	}
	if err := p.requireKeyword(keywordAS); err != nil {
		return nil, err
	}
	viewDefinition, bodyErr := p.analyseViewBody(explicitColumnNames)
	if bodyErr != nil {
		return nil, bodyErr
	}
	ending := viewEndsWithCheckOption
	if materialized {
		ending = viewEndsWithData
	}
	p.finishViewBody(ending)
	view.Definition = viewDefinition
	view.Columns = dialectkit.ColumnsFromNames(explicitColumnNames)
	if p.StrictColumnLists {
		view.UndeclaredColumns = ast.UndeclaredColumnsRefused
	}

	return mutation, nil
}

// parseCreateViewHead parses the words of a CREATE VIEW before the view's name. These are
// OR REPLACE, TEMP or TEMPORARY, MATERIALIZED, VIEW and IF NOT EXISTS.
//
// Returns orReplace (bool) which is true when the statement says OR REPLACE.
// Returns materialized (bool) which is true when the view is materialised.
// Returns ifNotExists (bool) which is true when the statement says IF NOT EXISTS.
// Returns err (error) when a keyword is missing or IF NOT EXISTS is not taken.
func (p *parser) parseCreateViewHead() (orReplace, materialized, ifNotExists bool, err error) {
	if err := p.requireKeyword(keywordCREATE); err != nil {
		return false, false, false, err
	}

	orReplace = p.IsKeyword("OR")
	p.skipOrReplace()

	p.MatchKeyword("TEMP")
	p.MatchKeyword("TEMPORARY")
	materialized = p.MatchKeyword(keywordMATERIALIZED)

	if err := p.requireKeyword(keywordVIEW); err != nil {
		return false, false, false, err
	}

	if p.IsKeyword("IF") && (orReplace || !materialized && !p.CockroachDBClauses) {
		return false, false, false, p.syntaxError("this CREATE VIEW does not take IF NOT EXISTS")
	}
	ifNotExists, err = p.MatchIfNotExists()
	if err != nil {
		return false, false, false, err
	}
	return orReplace, materialized, ifNotExists, nil
}

// skipOrReplace consumes an optional `OR REPLACE` qualifier when it is present.
func (p *parser) skipOrReplace() {
	if p.MatchKeyword("OR") {
		p.MatchKeyword("REPLACE")
	}
}

// analyseViewBody analyses the query body of a CREATE VIEW, CREATE TABLE ... AS or an
// extension's view-like statement, so the catalogue can store typed columns.
//
// A trailing WITH [CASCADED | LOCAL] CHECK OPTION or WITH [NO] DATA belongs to the
// statement, not its body, so it is left out. Anything else left after the body makes it
// malformed. A malformed body, or one whose analysis stops, fails the statement, and its
// error is recorded as the statement's and returned. A body the parser does not analyse,
// one that is no query or one nested beyond the parse depth limit, is recorded as an
// unanalysed part of the statement, which its mutation reports, and gives no analysis, so
// the catalogue falls back to the declared column names.
//
// Takes columnNames ([]string) which is the declared column list overlaid onto the
// inferred projection names.
//
// Returns *ast.RawQueryAnalysis which describes the body, or nil when it was not
// analysed.
// Returns error when the body is missing or malformed, or its analysis stops.
func (p *parser) analyseViewBody(columnNames []string) (*ast.RawQueryAnalysis, error) {
	body := trimViewBodySuffix(p.Tokens[p.Position:p.statementEnd()])
	if len(body) == 0 {
		return nil, p.syntaxError("expected the query the statement is defined by")
	}

	viewAnalysis, err := p.analyseIsolatedViewBody(body)
	switch {
	case errors.Is(err, dialectkit.ErrParseDepth):
		p.recordUnanalysedPart(body, "the query was not analysed, so the columns it gives are unknown: "+err.Error())
		return nil, nil
	case err != nil:
		return nil, p.recordSyntaxError(err)
	case viewAnalysis == nil:
		p.recordUnanalysedPart(body, "the body is not a query that can be analysed, so the columns it gives are unknown")
		return nil, nil
	}

	if len(columnNames) > 0 && !slices.ContainsFunc(viewAnalysis.OutputColumns, dialectkit.IsStarColumn) {
		undeclared := ast.UndeclaredColumnsKept
		if p.StrictColumnLists {
			undeclared = ast.UndeclaredColumnsRefused
		}
		if err := dialectkit.OverlayViewColumnNames(viewAnalysis, columnNames, undeclared); err != nil {
			return nil, p.recordSyntaxError(dialectkit.NewParseError(p.Current(), err.Error()))
		}
	}

	return viewAnalysis, nil
}

// finishViewBody moves past a body analyseViewBody has read and consumes the clause the
// statement may end with. A clause the statement does not take is left unread, so the
// statement-end check refuses it.
//
// Takes ending (viewBodyEnding) which names the clause the statement takes.
func (p *parser) finishViewBody(ending viewBodyEnding) {
	p.Position += len(trimViewBodySuffix(p.Tokens[p.Position:p.statementEnd()]))
	if !p.IsKeyword(keywordWITH) {
		return
	}
	start := p.Position
	p.Advance()
	switch ending {
	case viewEndsWithCheckOption:
		if !p.MatchKeyword("CASCADED") {
			p.MatchKeyword("LOCAL")
		}
		if p.MatchKeyword(keywordCHECK) && p.MatchKeyword("OPTION") {
			return
		}
	case viewEndsWithData:
		p.MatchKeyword("NO")
		if p.MatchKeyword("DATA") {
			return
		}
	}
	p.Position = start
}

// recordUnanalysedPart records a part of the statement the parser did not analyse, which
// the statement's mutation reports.
//
// Takes tokens ([]token) which are the part's tokens. At least one token is required.
// Takes message (string) which says what was not analysed and why.
func (p *parser) recordUnanalysedPart(tokens []token, message string) {
	p.unanalysedParts = append(p.unanalysedParts, ast.Warning{
		Message:           message,
		Span:              dialectkit.TokenRangeSpan(tokens, 0, len(tokens)),
		NullTestParameter: 0,
	})
}

// analyseIsolatedViewBody analyses a view body in a child parser with its own syntax
// record, requiring the body to end where its tokens do.
//
// Takes tokens ([]token) which are the view body's tokens.
//
// Returns *ast.RawQueryAnalysis which describes the body, or nil when it is not a query.
// Returns error when the body is malformed or has tokens left over.
func (p *parser) analyseIsolatedViewBody(tokens []token) (*ast.RawQueryAnalysis, error) {
	viewParser := p.newChildParser(tokens)
	viewParser.syntax = new(syntaxState)
	viewParser.parameterCount = 0
	if viewParser.Current().Kind != tokenLeftParen && !startsQuery(viewParser.Current()) {
		return nil, nil
	}
	analysis, err := viewParser.analyseSelect()
	if err == nil {
		err = viewParser.requireEnd()
	}
	if viewParser.syntax.err != nil {
		return nil, viewParser.syntax.err
	}
	return analysis, err
}

// parseDropView parses a DROP VIEW statement, recording CASCADE, which drops the views
// that read the view with it.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the view name fails to parse.
func (p *parser) parseDropView() (*ast.SchemaChange, error) {
	if err := p.requireKeyword(keywordDROP); err != nil {
		return nil, err
	}

	p.MatchKeyword(keywordMATERIALIZED)

	if err := p.requireKeyword(keywordVIEW); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	return p.parseDropTargets(func() (*ast.SchemaChange, error) {
		schema, viewName, nameError := p.parseRelationName()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewDropView(sqlmodel.TableName{Schema: schema, Name: viewName}, ifExists), nil
	}, true)
}

// trimViewBodySuffix drops the clause that may end a view statement after its body, which
// is a WITH [CASCADED | LOCAL] CHECK OPTION, or the WITH [NO] DATA of a materialised
// view.
//
// Takes tokens ([]token) which are the tokens after AS in a CREATE VIEW.
//
// Returns []token which are the tokens of the body alone.
func trimViewBodySuffix(tokens []token) []token {
	count := len(tokens)
	if count >= 2 && tokens[count-1].IsKeyword(tokenIdentifier, "DATA") {
		withIndex := count - 2
		if tokens[withIndex].IsKeyword(tokenIdentifier, "NO") {
			withIndex--
		}
		if withIndex >= 0 && tokens[withIndex].IsKeyword(tokenIdentifier, keywordWITH) {
			return tokens[:withIndex]
		}
		return tokens
	}
	if count < checkOptionClauseLength || !tokens[count-1].IsKeyword(tokenIdentifier, "OPTION") ||
		!tokens[count-2].IsKeyword(tokenIdentifier, keywordCHECK) {
		return tokens
	}
	withIndex := count - checkOptionClauseLength
	if tokens[withIndex].IsKeyword(tokenIdentifier, "CASCADED") || tokens[withIndex].IsKeyword(tokenIdentifier, "LOCAL") {
		withIndex--
	}
	if withIndex < 0 || !tokens[withIndex].IsKeyword(tokenIdentifier, keywordWITH) {
		return tokens
	}
	return tokens[:withIndex]
}
