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

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// checkOptionTokenCount is the number of tokens in the WITH CHECK OPTION that may close
	// a view's query. WITH CASCADED CHECK OPTION and WITH LOCAL CHECK OPTION hold one more.
	checkOptionTokenCount = 3
)

const (
	// primaryKeyName is the name MySQL gives every primary key, which DROP INDEX and DROP
	// CONSTRAINT may name it by.
	primaryKeyName = "PRIMARY"

	// maxKeyNameSuffixes bounds the numbered names MySQL tries for an unnamed key.
	maxKeyNameSuffixes = 100
)

// parseCreateIndex parses a CREATE [UNIQUE | FULLTEXT | SPATIAL] INDEX statement, which
// is the index's name and type, the table, an index type written after it, the key parts,
// and the index, ALGORITHM and LOCK options after them.
//
// Takes release (dialect.ServerVersion) which is the MySQL release, or zero for a
// flavour.
//
// Returns *ast.SchemaChange which describes the new index.
// Returns error when the statement is malformed.
func (p *parser) parseCreateIndex(release dialect.ServerVersion) (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	replaces := p.matchOrReplace()

	unique := p.MatchKeyword(keywordUNIQUE)
	fullText := !unique && p.MatchKeyword("FULLTEXT")
	if !unique && !fullText {
		p.MatchKeyword("SPATIAL")
	}

	if _, err := p.ExpectKeyword("INDEX"); err != nil {
		return nil, err
	}

	ifNotExists, err := p.createGuard(statementKindCreateIndex, release, replaces)
	if err != nil {
		return nil, err
	}

	indexName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}

	if p.MatchKeyword(keywordUSING) {
		p.Advance()
	}

	if _, err := p.ExpectKeyword(keywordON); err != nil {
		return nil, err
	}

	schema, tableName, tableError := p.parseSchemaQualifiedName()
	if tableError != nil {
		return nil, tableError
	}

	p.skipIndexOptions()
	columns, err := p.parseMySQLColumnList()
	if err != nil {
		return nil, err
	}
	if err := p.skipIndexStatementOptions(); err != nil {
		return nil, err
	}

	return ast.NewSchemaChange(&ast.CreateIndex{
		Table:          sqlmodel.TableName{Schema: schema, Name: tableName},
		Index:          ast.NewIndex(indexName, columns, unique, fullText),
		IndexScope:     ast.IndexNamesInTable,
		IfNotExists:    ifNotExists,
		Elements:       nil,
		ReadingClauses: nil,
	}), nil
}

// parseDropIndex parses a DROP INDEX ... ON table statement and the ALGORITHM and LOCK
// options after it.
//
// Returns *ast.SchemaChange which describes the index to drop, marked IF EXISTS when the
// statement says so.
// Returns error when the statement is malformed, including when ON names no table.
func (p *parser) parseDropIndex() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence(keywordDROP, "INDEX"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	indexName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}

	if _, err := p.ExpectKeyword(keywordON); err != nil {
		return nil, err
	}
	schema, tableName, tableError := p.parseSchemaQualifiedName()
	if tableError != nil {
		return nil, tableError
	}
	if err := p.skipOnlineDDLOptions(); err != nil {
		return nil, err
	}
	if strings.EqualFold(indexName, primaryKeyName) {
		return droppedPrimaryKey(schema, tableName), nil
	}

	return ast.NewSchemaChange(&ast.DropIndex{
		Index:     sqlmodel.TableName{Schema: schema, Name: indexName},
		Table:     sqlmodel.TableName{Schema: schema, Name: tableName},
		DropGuard: ast.DropGuard{IfExists: ifExists},
	}), nil
}

// parseCreateView parses a CREATE [OR REPLACE] VIEW statement, whose query runs to the
// end of the statement after AS, and may close with WITH [CASCADED | LOCAL] CHECK OPTION.
//
// Takes release (dialect.ServerVersion) which is the MySQL release, or zero for a
// flavour.
//
// Returns *ast.SchemaChange which describes the new view.
// Returns error when the statement is malformed.
func (p *parser) parseCreateView(release dialect.ServerVersion) (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}

	replaces := p.IsKeyword("OR")
	p.skipOrReplace()

	p.skipViewPrefixes()

	if _, err := p.ExpectKeyword("VIEW"); err != nil {
		return nil, err
	}

	ifNotExists, err := p.createGuard(statementKindCreateView, release, replaces)
	if err != nil {
		return nil, err
	}

	schema, viewName, nameError := p.parseSchemaQualifiedName()
	if nameError != nil {
		return nil, nameError
	}

	var columnNames []string
	if p.Current().Kind == tokenLeftParen {
		names, listError := p.parseColumnList()
		if listError != nil {
			return nil, listError
		}
		columnNames = names
	}

	if _, err := p.ExpectKeyword(keywordAS); err != nil {
		return nil, err
	}

	view := ast.NewCreateView(sqlmodel.TableName{Schema: schema, Name: viewName})
	view.IfNotExists = ifNotExists
	view.Replaces = replaces
	mutation := ast.NewSchemaChange(view)
	viewDefinition, unanalysed, err := p.analyseViewBody(columnNames, "view "+viewName)
	if err != nil {
		return nil, err
	}
	view.Definition = viewDefinition
	mutation.UnanalysedParts = unanalysed
	view.Columns = dialectkit.ColumnsFromNames(columnNames)
	view.UndeclaredColumns = ast.UndeclaredColumnsRefused

	return mutation, nil
}

// analyseViewBody analyses the query of a CREATE VIEW, or of CREATE TABLE ... AS, which
// runs from the current token to the end of the statement, and consumes it.
//
// A trailing WITH [CASCADED | LOCAL] CHECK OPTION and a closing semicolon are excluded
// from the view's query. The query must consume all tokens before them.
//
// A malformed query fails the statement with its syntax error. A query Seagull cannot
// analyse, a TABLE statement or one nested past the parse depth, gives no analysis and is
// reported as an unanalysed part, so the object still exists with the columns its
// declaration names. A panic in the inner analyser, or an interrupt of its walk, is left
// to ApplyDDL, which fails the statement with it.
//
// Takes columnNames ([]string) which are any explicitly declared column names.
// Takes object (string) which names the object the query defines, such as "view v", for
// the unanalysed part's message.
//
// Returns *ast.RawQueryAnalysis which is the analysed query, or nil when it is not
// analysed.
// Returns []ast.Warning which holds the unanalysed part when the query is not analysed.
// Returns error when the query is missing or malformed.
func (p *parser) analyseViewBody(columnNames []string, object string) (*ast.RawQueryAnalysis, []ast.Warning, error) {
	end := len(p.Tokens)
	for end > p.Position && p.Tokens[end-1].Kind == tokenSemicolon {
		end--
	}
	bodyTokens := trimViewCheckOption(p.Tokens[p.Position:end])
	if len(bodyTokens) == 0 {
		return nil, nil, p.syntaxErrorAt("expected a query after AS")
	}
	p.Position = len(p.Tokens)
	unanalysed := func(message string) []ast.Warning {
		return []ast.Warning{{Message: message, Span: dialectkit.TokenRangeSpan(bodyTokens, 0, len(bodyTokens))}}
	}

	if !startsQuery(bodyTokens[0]) && classifyParenthesisedStatement(bodyTokens) != statementKindSelect {
		if opensTableStatement(bodyTokens) {
			return nil, unanalysed("the TABLE statement that defines " + object +
				" is not analysed, so its columns are not known; write SELECT * FROM the table instead"), nil
		}
		err := dialectkit.NewParseError(bodyTokens[0], "expected a query after AS")
		p.recordSyntaxError(err)
		return nil, nil, err
	}

	viewParser := p.newChildParser(bodyTokens)
	viewAnalysis, err := viewParser.analyseSelect()
	if err == nil {
		err = viewParser.requireEnd()
	}
	if viewParser.syntaxError != nil {
		err = viewParser.syntaxError
	}
	if errors.Is(err, dialectkit.ErrParseDepth) {
		return nil, unanalysed(fmt.Sprintf("the query that defines %s nests more deeply than the parse depth limit of %d, "+
			"so its columns are not known", object, p.maxParseDepth)), nil
	}
	if err == nil && viewAnalysis == nil {
		err = dialectkit.NewParseError(bodyTokens[0], "expected a query after AS")
	}
	if err != nil {
		p.recordSyntaxError(err)
		return nil, nil, err
	}
	if err := p.overlayViewColumns(viewAnalysis, columnNames); err != nil {
		return nil, nil, err
	}
	return viewAnalysis, nil, nil
}

// overlayViewColumns renames a view query's columns by the view's declared column list,
// which must name every column, when the query holds no star.
//
// Takes viewAnalysis (*ast.RawQueryAnalysis) whose output columns are renamed in place.
// Takes columnNames ([]string) which are the declared column names.
//
// Returns error, also recorded as the parser's syntax error, when the list names fewer or
// more columns than the query gives.
func (p *parser) overlayViewColumns(viewAnalysis *ast.RawQueryAnalysis, columnNames []string) error {
	if len(columnNames) == 0 || slices.ContainsFunc(viewAnalysis.OutputColumns, dialectkit.IsStarColumn) {
		return nil
	}
	if overlayErr := dialectkit.OverlayViewColumnNames(viewAnalysis, columnNames, ast.UndeclaredColumnsRefused); overlayErr != nil {
		err := p.syntaxErrorAt(overlayErr.Error())
		p.recordSyntaxError(err)
		return err
	}
	return nil
}

// skipOrReplace consumes an optional OR REPLACE clause.
func (p *parser) skipOrReplace() {
	if p.MatchKeyword("OR") {
		p.MatchKeyword("REPLACE")
	}
}

// matchOrReplace consumes the OR REPLACE of a CREATE when the dialect lets a CREATE of a
// table, index, database or trigger say it, and leaves it for the statement to refuse
// otherwise.
//
// Returns bool which is true when OR REPLACE was consumed.
func (p *parser) matchOrReplace() bool {
	if !p.CreateOrReplace || !p.IsKeyword("OR") || !p.Peek().IsKeyword(tokenIdentifier, "REPLACE") {
		return false
	}
	p.Advance()
	p.Advance()
	return true
}

// skipViewPrefixes consumes ALGORITHM, DEFINER, and SQL SECURITY prefixes.
func (p *parser) skipViewPrefixes() {
	if p.MatchKeyword("ALGORITHM") {
		if p.Current().Kind == tokenOperator && p.Current().Value == "=" {
			p.Advance()
		}
		p.Advance()
	}

	if p.MatchKeyword("DEFINER") {
		p.skipDefinerClause()
	}

	if p.MatchKeyword("SQL") {
		p.MatchKeyword("SECURITY")
		p.Advance()
	}
}

// skipDefinerClause consumes a DEFINER = user clause on a CREATE statement, such as
// DEFINER = `root`@`localhost`, 'app'@'%' or CURRENT_USER(), up to the next modifier or
// the object keyword.
func (p *parser) skipDefinerClause() {
	if p.Current().Kind == tokenOperator && p.Current().Value == "=" {
		p.Advance()
	}
	for !p.AtEnd() && p.Current().Kind != tokenEOF && p.Current().Kind != tokenSemicolon {
		upper := p.Current().Keyword(tokenIdentifier)
		if _, isObject := createObjectKinds[upper]; isObject || upper == keywordSQL || upper == "ALGORITHM" || upper == "EVENT" {
			return
		}
		p.Advance()
	}
}

// parseDropView parses a DROP VIEW statement, which may name several views, and the
// RESTRICT or CASCADE after them.
//
// Returns *ast.SchemaChange which drops the first view, carrying a drop of each other
// view as an additional mutation, each marked IF EXISTS when the statement says so.
// Returns error when the statement is malformed.
func (p *parser) parseDropView() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence(keywordDROP, "VIEW"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	drops, err := p.parseDroppedNames(ast.NewDropView, ifExists)
	if err != nil {
		return nil, err
	}
	if !p.MatchKeyword(keywordRESTRICT) {
		p.MatchKeyword(keywordCASCADE)
	}
	return collectAlterTableActions(drops), nil
}

// parseCreateSequence parses a MariaDB CREATE SEQUENCE statement, passing over its
// options. A dialect without sequences records nothing.
//
// Returns *ast.SchemaChange which creates the sequence, or nil without sequences.
// Returns error when the sequence's name is malformed.
func (p *parser) parseCreateSequence() (*ast.SchemaChange, error) {
	if !p.Sequences {
		p.Position = len(p.Tokens)
		return nil, nil
	}
	replaces := false
	for !p.AtEnd() && !p.MatchKeyword(keywordSEQUENCE) {
		replaces = replaces || p.IsKeyword("REPLACE")
		p.Advance()
	}
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	schema, name, nameError := p.parseSchemaQualifiedName()
	if nameError != nil {
		return nil, nameError
	}
	p.Position = len(p.Tokens)
	return ast.NewSchemaChange(&ast.CreateSequence{
		Sequence:    sqlmodel.TableName{Schema: schema, Name: name},
		IfNotExists: ifNotExists,
		Replaces:    replaces,
		Owner:       sqlmodel.ColumnOrigin{},
		Columns:     nil,
	}), nil
}

// parseDropSequence parses a MariaDB DROP SEQUENCE statement, which may name several
// sequences. A dialect without sequences records nothing.
//
// Returns *ast.SchemaChange which drops the first sequence, carrying a drop of each other
// one as an additional mutation, or nil without sequences.
// Returns error when a name is malformed.
func (p *parser) parseDropSequence() (*ast.SchemaChange, error) {
	if !p.Sequences {
		p.Position = len(p.Tokens)
		return nil, nil
	}
	for !p.AtEnd() && !p.MatchKeyword(keywordSEQUENCE) {
		p.Advance()
	}
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	var drops []*ast.SchemaChange
	for {
		schema, name, nameError := p.parseSchemaQualifiedName()
		if nameError != nil {
			return nil, nameError
		}
		drops = append(drops, ast.NewSchemaChange(&ast.DropSequence{
			Sequence:  sqlmodel.TableName{Schema: schema, Name: name},
			DropGuard: ast.DropGuard{IfExists: ifExists},
		}))
		if p.Current().Kind != tokenComma {
			return collectAlterTableActions(drops), nil
		}
		p.Advance()
	}
}

// parseDroppedNames parses the comma-separated names a DROP TABLE or DROP VIEW statement
// drops, giving a drop of each.
//
// Takes drop (func(sqlmodel.TableName, bool) *ast.SchemaChange) which builds a DROP
// mutation for each qualified name.
// Takes ifExists (bool) which is true when the statement says IF EXISTS.
//
// Returns []*ast.SchemaChange which holds one drop per name, in order.
// Returns error when a name is malformed.
func (p *parser) parseDroppedNames(drop func(sqlmodel.TableName, bool) *ast.SchemaChange, ifExists bool) ([]*ast.SchemaChange, error) {
	var drops []*ast.SchemaChange
	for {
		schema, name, nameError := p.parseSchemaQualifiedName()
		if nameError != nil {
			return nil, nameError
		}
		drops = append(drops, drop(sqlmodel.TableName{Schema: schema, Name: name}, ifExists))
		if p.Current().Kind != tokenComma {
			return drops, nil
		}
		p.Advance()
	}
}

// parseCreateOrDropTrigger parses a CREATE or DROP TRIGGER statement.
//
// Takes kind (statementKind) which selects between the CREATE and DROP trigger entry
// points.
//
// Returns *ast.SchemaChange which describes the trigger mutation.
// Returns error when the statement is malformed.
func (p *parser) parseCreateOrDropTrigger(kind statementKind) (*ast.SchemaChange, error) {
	if kind == statementKindCreateTrigger {
		return p.parseCreateTrigger()
	}
	return p.parseDropTrigger()
}

// parseCreateTrigger parses a CREATE TRIGGER statement up to the table it is on. The
// trigger's body, which runs to the end of the statement, is not read.
//
// Returns *ast.SchemaChange which describes the new trigger.
// Returns error when the statement is malformed, including when ON names no table.
func (p *parser) parseCreateTrigger() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	p.matchOrReplace()

	if p.MatchKeyword("DEFINER") {
		p.skipDefinerClause()
	}

	if _, err := p.ExpectKeyword("TRIGGER"); err != nil {
		return nil, err
	}

	if _, err := p.MatchIfNotExists(); err != nil {
		return nil, err
	}

	triggerName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}

	for !p.AtEnd() && !p.IsKeyword(keywordON) {
		p.Advance()
	}

	if _, err := p.ExpectKeyword(keywordON); err != nil {
		return nil, err
	}
	tableSchema, tableName, tableError := p.parseSchemaQualifiedName()
	if tableError != nil {
		return nil, tableError
	}

	p.Position = len(p.Tokens)

	return ast.NewSchemaChange(&ast.CreateTrigger{
		Trigger: sqlmodel.TableName{Name: triggerName, Schema: ""},
		Table:   sqlmodel.TableName{Schema: tableSchema, Name: tableName},
	}), nil
}

// parseDropTrigger parses the body of a DROP TRIGGER statement.
//
// Returns *ast.SchemaChange which describes the trigger to drop, marked IF EXISTS when
// the statement says so.
// Returns error when the statement is malformed.
func (p *parser) parseDropTrigger() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence(keywordDROP, "TRIGGER"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	triggerSchema, triggerName, nameError := p.parseSchemaQualifiedName()
	if nameError != nil {
		return nil, nameError
	}

	return ast.NewSchemaChange(&ast.DropTrigger{
		Trigger:   sqlmodel.TableName{Schema: triggerSchema, Name: triggerName},
		DropGuard: ast.DropGuard{IfExists: ifExists},
		Table:     sqlmodel.TableName{},
	}), nil
}

// parseCreateDatabase parses a CREATE DATABASE/SCHEMA statement.
//
// Returns *ast.SchemaChange which describes the new schema.
// Returns error when the statement is malformed.
func (p *parser) parseCreateDatabase() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	replace := p.matchOrReplace()
	if _, expectError := p.ExpectKeyword(keywordDATABASE, keywordSCHEMA); expectError != nil {
		return nil, expectError
	}

	if _, err := p.MatchIfNotExists(); err != nil {
		return nil, err
	}

	databaseName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}

	if err := p.parseDatabaseOptions(); err != nil {
		return nil, err
	}

	created := ast.NewSchemaChange(&ast.CreateSchema{Name: databaseName, Cluster: "", Engine: "", Comment: ""})
	if replace {
		return replacing(ast.NewSchemaChange(&ast.DropSchema{
			Name:      databaseName,
			DropGuard: ast.DropGuard{IfExists: true},
			Cluster:   "",
		}), created), nil
	}
	return created, nil
}

// parseDropDatabase parses a DROP DATABASE/SCHEMA statement.
//
// Returns *ast.SchemaChange which describes the schema to drop, marked IF EXISTS when the
// statement says so.
// Returns error when the statement is malformed.
func (p *parser) parseDropDatabase() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordDROP); err != nil {
		return nil, err
	}
	if _, expectError := p.ExpectKeyword(keywordDATABASE, keywordSCHEMA); expectError != nil {
		return nil, expectError
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	databaseName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}

	return ast.NewSchemaChange(&ast.DropSchema{Name: databaseName, DropGuard: ast.DropGuard{IfExists: ifExists}, Cluster: ""}), nil
}

// parseDatabaseOptions consumes the options of CREATE DATABASE. These are CHARACTER SET
// or CHARSET, COLLATE, ENCRYPTION and MariaDB's COMMENT, each written with or without
// DEFAULT before it and an '=' before its value.
//
// Returns error when an option names no value.
func (p *parser) parseDatabaseOptions() error {
	for {
		p.MatchKeyword(keywordDEFAULT)
		switch {
		case p.isCharacterSetStart(), p.IsKeyword(keywordCOLLATE):
			if err := p.parseCharacterSetOrCollation(); err != nil {
				return err
			}
		case p.MatchKeyword("ENCRYPTION"), p.MatchKeyword(keywordCOMMENT):
			p.matchOperator(operatorEquals)
			if err := p.expectStringLiteral("a database option"); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

// skipIndexStatementOptions consumes, in any order, the options that may follow the key
// parts of CREATE INDEX. These are the index options skipIndexOptions reads and the
// ALGORITHM, LOCK, WAIT and NOWAIT options skipOnlineDDLOptions reads.
//
// Returns error when an option names no value.
func (p *parser) skipIndexStatementOptions() error {
	for {
		start := p.Position
		p.skipIndexOptions()
		if err := p.skipOnlineDDLOptions(); err != nil {
			return err
		}
		if p.Position == start {
			return nil
		}
	}
}

// skipOnlineDDLOptions consumes the ALGORITHM and LOCK options of an index statement,
// each written with or without an '=', and MariaDB's WAIT n and NOWAIT.
//
// Returns error when an option names no value.
func (p *parser) skipOnlineDDLOptions() error {
	for {
		switch {
		case p.MatchKeyword("ALGORITHM"), p.MatchKeyword("LOCK"):
			p.matchOperator(operatorEquals)
			if err := p.expectOptionValue(); err != nil {
				return err
			}
		case p.MatchKeyword("WAIT"):
			if err := p.expectOptionValue(); err != nil {
				return err
			}
		case p.MatchKeyword("NOWAIT"):
		default:
			return nil
		}
	}
}

// parseAlterTableAlterColumn parses an ALTER COLUMN action, recording SET DEFAULT and
// DROP DEFAULT and passing over any other change, such as ALTER INDEX's visibility.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which records a default change, or nil for any other action.
// Returns error when the column name is missing or the action is malformed.
func (p *parser) parseAlterTableAlterColumn(schema, tableName string) (*ast.SchemaChange, error) {
	if p.IsKeyword(keywordINDEX, keywordCHECK, keywordCONSTRAINT) {
		return nil, p.skipAlterTableMiscAction()
	}
	p.MatchKeyword(keywordCOLUMN)
	columnName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}
	present := p.changesColumnDefault(keywordSET)
	if !present && !p.changesColumnDefault(keywordDROP) {
		return nil, p.skipAlterTableMiscAction()
	}
	if err := p.skipAlterTableMiscAction(); err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.AlterColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Column:           columnName,
		Action:           ast.SetDefault(present),
		Placement:        ast.Placement{},
		IfColumnExists:   false,
	}), nil
}

// changesColumnDefault reports whether the action ahead is SET DEFAULT or DROP DEFAULT.
//
// Takes verb (string) which is SET or DROP.
//
// Returns bool which is true when the verb and DEFAULT follow.
func (p *parser) changesColumnDefault(verb string) bool {
	return p.IsKeyword(verb) && p.Peek().IsKeyword(tokenIdentifier, keywordDEFAULT)
}

// parseDroppedConstraint parses the name a DROP CONSTRAINT, DROP CHECK or DROP FOREIGN
// KEY action drops.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which drops the named constraint.
// Returns error when the name is missing.
func (p *parser) parseDroppedConstraint(schema, tableName string) (*ast.SchemaChange, error) {
	if _, err := p.MatchIfExists(); err != nil {
		return nil, err
	}
	constraintName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}
	if strings.EqualFold(constraintName, primaryKeyName) {
		return droppedPrimaryKey(schema, tableName), nil
	}
	return ast.NewSchemaChange(&ast.DropConstraint{
		AlterTableTarget:   ast.AlterTable(schema, tableName),
		Name:               constraintName,
		PrimaryKey:         false,
		IfConstraintExists: false,
		Cascade:            false,
	}), nil
}

// droppedPrimaryKey drops a table's primary key, as DROP PRIMARY KEY does and dropping
// the index or constraint by its name PRIMARY does.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which drops the key.
func droppedPrimaryKey(schema, tableName string) *ast.SchemaChange {
	return ast.NewSchemaChange(&ast.DropConstraint{
		AlterTableTarget:   ast.AlterTable(schema, tableName),
		PrimaryKey:         true,
		Name:               "",
		IfConstraintExists: false,
		Cascade:            false,
	})
}

// replacing returns the mutations a CREATE OR REPLACE makes. That is the drop of the
// object the statement names, followed by the creation and anything it carries.
//
// Takes drop (*ast.SchemaChange) which drops the object of the same name.
// Takes created (*ast.SchemaChange) which creates the new one.
//
// Returns *ast.SchemaChange which is the drop, carrying the creation.
func replacing(drop, created *ast.SchemaChange) *ast.SchemaChange {
	drop.AdditionalMutations = append([]*ast.SchemaChange{created}, created.AdditionalMutations...)
	created.AdditionalMutations = nil
	return drop
}

// trimViewCheckOption returns a view's query without the WITH [CASCADED | LOCAL] CHECK
// OPTION that may close it.
//
// Takes tokens ([]token) which are the tokens after AS, to the end of the statement.
//
// Returns []token which are the query's tokens.
func trimViewCheckOption(tokens []token) []token {
	clause := len(tokens) - checkOptionTokenCount
	if clause < 0 || !tokens[clause+1].IsKeyword(tokenIdentifier, keywordCHECK) ||
		!tokens[clause+2].IsKeyword(tokenIdentifier, "OPTION") {
		return tokens
	}
	if tokens[clause].IsKeyword(tokenIdentifier, keywordWITH) {
		return tokens[:clause]
	}
	if clause > 0 && (tokens[clause].IsKeyword(tokenIdentifier, "CASCADED") || tokens[clause].IsKeyword(tokenIdentifier, "LOCAL")) &&
		tokens[clause-1].IsKeyword(tokenIdentifier, keywordWITH) {
		return tokens[:clause-1]
	}
	return tokens
}

// opensTableStatement reports whether tokens open a TABLE statement, written alone or in
// parentheses, which Seagull does not analyse.
//
// Takes tokens ([]token) which are the query's tokens.
//
// Returns bool which is true for a TABLE statement.
func opensTableStatement(tokens []token) bool {
	for _, current := range tokens {
		if current.Kind != tokenLeftParen {
			return current.IsKeyword(tokenIdentifier, "TABLE")
		}
	}
	return false
}

// parseAlterTableOptions reads an ALTER TABLE action the catalogue records only in part,
// such as table options like ENGINE=InnoDB COMMENT='...' or ALGORITHM = INPLACE, up to
// the next comma. A COMMENT among them gives the table its comment.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which sets the table's comment, or nil when the action gives
// none.
// Returns error when a parenthesised group in the action is unmatched.
func (p *parser) parseAlterTableOptions(schema, tableName string) (*ast.SchemaChange, error) {
	var mutation *ast.SchemaChange
	for !p.AtEnd() && p.Current().Kind != tokenComma &&
		p.Current().Kind != tokenSemicolon && p.Current().Kind != tokenEOF {
		if p.Current().Kind == tokenLeftParen {
			if err := p.skipParenthesised(); err != nil {
				return nil, err
			}
			continue
		}
		if p.IsKeyword(keywordCOMMENT) && p.opensCommentOption() {
			mutation = ast.NewSchemaChange(&ast.Comment{
				Object:              sqlmodel.TableName{Schema: schema, Name: tableName},
				On:                  ast.ObjectKindTable,
				Text:                p.commentOptionValue(),
				ClusterClause:       ast.ClusterClause{},
				Column:              "",
				RequireObject:       false,
				ArrayType:           false,
				SchemaQualifiedType: false,
				BuiltinType:         nil,
				IfColumnExists:      false,
			})
		}
		p.Advance()
	}
	return mutation, nil
}

// opensCommentOption reports whether the COMMENT at the current token is followed by a
// string, written with or without an '=' before it, as a COMMENT table option is.
//
// Returns bool which is true when a string follows.
func (p *parser) opensCommentOption() bool {
	value := p.Peek()
	if value.Kind == tokenOperator && value.Value == operatorEquals {
		value = p.PeekAt(2)
	}
	return value.Kind == tokenString
}
