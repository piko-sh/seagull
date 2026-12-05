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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// parseCreateSchema parses a CREATE SCHEMA statement.
//
// Returns *ast.SchemaChange which describes the create schema mutation.
// Returns error when the schema identifier cannot be parsed.
func (p *parser) parseCreateSchema() (*ast.SchemaChange, error) {
	if err := p.expectKeywords(keywordCREATE, keywordSCHEMA); err != nil {
		return nil, err
	}

	if _, err := p.MatchIfNotExists(); err != nil {
		return nil, err
	}

	schemaName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}

	return ast.NewSchemaChange(&ast.CreateSchema{Name: schemaName, Cluster: "", Engine: "", Comment: ""}), nil
}

// parseDropSchema parses a DROP SCHEMA statement.
//
// Returns *ast.SchemaChange which describes the drop schema mutation.
// Returns error when the schema identifier cannot be parsed.
func (p *parser) parseDropSchema() (*ast.SchemaChange, error) {
	if err := p.expectKeywords(keywordDROP, keywordSCHEMA); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	schemaName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}

	p.MatchKeyword(keywordCASCADE)
	p.MatchKeyword(keywordRESTRICT)

	return ast.NewSchemaChange(&ast.DropSchema{Name: schemaName, DropGuard: ast.DropGuard{IfExists: ifExists}, Cluster: ""}), nil
}

// parseCreateSequence parses a CREATE SEQUENCE statement.
//
// Returns *ast.SchemaChange which describes the create sequence mutation, including any
// OWNED BY target.
// Returns error when the sequence name or options cannot be parsed.
func (p *parser) parseCreateSequence() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	replaces := p.skipOrReplace()
	p.skipTemporary()
	if _, err := p.ExpectKeyword("SEQUENCE"); err != nil {
		return nil, err
	}

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	schema, sequenceName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}

	ownedByTable, ownedByColumn, ownedError := p.parseSequenceOptions()
	if ownedError != nil {
		return nil, ownedError
	}

	return ast.NewSchemaChange(&ast.CreateSequence{
		Sequence:    sqlmodel.TableName{Schema: schema, Name: sequenceName},
		IfNotExists: ifNotExists,
		Owner:       sqlmodel.ColumnOrigin{Table: sqlmodel.TableName{Schema: "", Name: ownedByTable}, Column: ownedByColumn},
		Replaces:    replaces,
		Columns:     nil,
	}), nil
}

// parseSequenceOptions parses the options of a CREATE SEQUENCE until one is not an
// option. The options are START [WITH] n, INCREMENT [BY] n, MINVALUE n, NO MINVALUE,
// MAXVALUE n, NO MAXVALUE, [NO] CYCLE and OWNED BY {table[.column] | NONE}.
//
// Returns ownedTable (string) which is the owning table, empty when none.
// Returns ownedColumn (string) which is the owning column, empty when none.
// Returns error when an option misses its value or the OWNED BY target cannot be parsed.
func (p *parser) parseSequenceOptions() (ownedTable string, ownedColumn string, err error) {
	for {
		if p.MatchKeyword("OWNED") {
			table, column, ownedError := p.parseOwnedByClause()
			if ownedError != nil {
				return "", "", ownedError
			}
			ownedTable, ownedColumn = table, column
			continue
		}
		matched, valueError := p.parseSequenceValueOption()
		if valueError != nil {
			return "", "", valueError
		}
		if !matched && !p.matchSequenceFlag() {
			return ownedTable, ownedColumn, nil
		}
	}
}

// parseOwnedByClause parses the rest of an OWNED BY option once OWNED is consumed.
//
// Returns table (string) which is the owning table, empty for NONE.
// Returns column (string) which is the owning column, empty when none.
// Returns error when BY is missing or the target cannot be parsed.
func (p *parser) parseOwnedByClause() (table string, column string, err error) {
	if _, err := p.ExpectKeyword(keywordBY); err != nil {
		return "", "", err
	}
	if p.MatchKeyword("NONE") {
		return "", "", nil
	}
	return p.parseOwnedByTarget()
}

// parseSequenceValueOption parses a sequence option that takes a number, such as START
// [WITH] n, INCREMENT [BY] n, MINVALUE n or MAXVALUE n.
//
// Returns bool which is true when the next tokens were such an option.
// Returns error when the option misses its number.
func (p *parser) parseSequenceValueOption() (bool, error) {
	switch {
	case p.MatchKeyword("START"):
		p.MatchKeyword(keywordWITH)
	case p.MatchKeyword("INCREMENT"):
		p.MatchKeyword(keywordBY)
	case p.MatchKeyword("MINVALUE"), p.MatchKeyword("MAXVALUE"):
	default:
		return false, nil
	}
	return true, p.requireSequenceNumber()
}

// matchSequenceFlag consumes a sequence option that takes no value, such as CYCLE, NO
// MINVALUE, NO MAXVALUE or NO CYCLE.
//
// Returns bool which is true when such an option was consumed.
func (p *parser) matchSequenceFlag() bool {
	switch {
	case p.MatchKeyword("CYCLE"):
		return true
	case p.IsKeyword("NO") && (p.Peek().IsKeyword(tokenIdentifier, "MINVALUE") ||
		p.Peek().IsKeyword(tokenIdentifier, "MAXVALUE") || p.Peek().IsKeyword(tokenIdentifier, "CYCLE")):
		p.Advance()
		p.Advance()
		return true
	default:
		return false
	}
}

// requireSequenceNumber consumes the number a sequence option takes, signed or not.
//
// Returns error when there is no number.
func (p *parser) requireSequenceNumber() error {
	current := p.Current()
	if current.Kind == tokenOperator && (current.Raw == "-" || current.Raw == "+") && p.Peek().Kind == tokenNumber {
		p.Advance()
	}
	if p.Current().Kind != tokenNumber {
		return p.syntaxErrorAt("expected a number")
	}
	p.Advance()
	return nil
}

// parseOwnedByTarget parses an OWNED BY table or table.column reference.
//
// Returns tableName (string) which is the owning table name.
// Returns columnName (string) which is the owning column name, empty when only a table
// was provided.
// Returns error when an identifier cannot be parsed.
func (p *parser) parseOwnedByTarget() (tableName string, columnName string, err error) {
	tableName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return "", "", nameError
	}
	if p.Current().Kind != tokenDot {
		return tableName, "", nil
	}
	p.Advance()
	columnName, columnError := p.parseIdentifierOrKeyword()
	if columnError != nil {
		return "", "", columnError
	}
	return tableName, columnName, nil
}

// parseDropSequence parses a DROP SEQUENCE statement.
//
// Returns *ast.SchemaChange which describes the drop sequence mutation.
// Returns error when the sequence name cannot be parsed.
func (p *parser) parseDropSequence() (*ast.SchemaChange, error) {
	if err := p.expectKeywords(keywordDROP, "SEQUENCE"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	schema, sequenceName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}

	p.MatchKeyword(keywordCASCADE)
	p.MatchKeyword(keywordRESTRICT)

	return ast.NewSchemaChange(&ast.DropSequence{
		Sequence:  sqlmodel.TableName{Schema: schema, Name: sequenceName},
		DropGuard: ast.DropGuard{IfExists: ifExists},
	}), nil
}

// parseCreateIndex parses a CREATE INDEX statement.
//
// Returns *ast.SchemaChange which describes the create index mutation including target
// table and optional index name.
// Returns error when an identifier or schema name cannot be parsed.
func (p *parser) parseCreateIndex() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}

	unique := p.MatchKeyword(keywordUNIQUE)

	if _, err := p.ExpectKeyword("INDEX"); err != nil {
		return nil, err
	}

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	indexName := ""
	if !p.IsKeyword(keywordON) {
		name, nameError := p.parseIdentifierOrKeyword()
		if nameError != nil {
			return nil, nameError
		}
		indexName = name
	}

	if _, err := p.ExpectKeyword(keywordON); err != nil {
		return nil, err
	}

	schema, tableName, tableError := p.parseRelationName()
	if tableError != nil {
		return nil, tableError
	}

	if p.MatchKeyword(keywordUSING) {
		p.Advance()
	}

	start := p.Position
	if err := p.skipParenthesised(); err != nil {
		return nil, err
	}
	columns := dialectkit.IndexColumnNames(p.Tokens[start+1:p.Position-1], tokenIdentifier, tokenComma)

	return ast.NewSchemaChange(&ast.CreateIndex{
		Table:          sqlmodel.TableName{Schema: schema, Name: tableName},
		Index:          ast.NewIndex(indexName, columns, unique, false),
		IfNotExists:    ifNotExists,
		Elements:       nil,
		ReadingClauses: nil,
		IndexScope:     ast.IndexNamesInSchema,
	}), nil
}

// parseDropIndex parses a DROP INDEX statement.
//
// Returns *ast.SchemaChange which describes the drop index mutation.
// Returns error when the index name cannot be parsed.
func (p *parser) parseDropIndex() (*ast.SchemaChange, error) {
	if err := p.expectKeywords(keywordDROP, "INDEX"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	schema, indexName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}
	p.MatchKeyword(keywordCASCADE)
	p.MatchKeyword(keywordRESTRICT)

	return ast.NewSchemaChange(&ast.DropIndex{
		Index:     sqlmodel.TableName{Schema: schema, Name: indexName},
		Table:     sqlmodel.TableName{},
		DropGuard: ast.DropGuard{IfExists: ifExists},
	}), nil
}

// parseComment parses a COMMENT ON target IS value statement.
//
// Returns *ast.SchemaChange which describes the comment target.
// Returns error when the comment target cannot be parsed.
func (p *parser) parseComment() (*ast.SchemaChange, error) {
	if err := p.expectKeywords("COMMENT", keywordON); err != nil {
		return nil, err
	}
	if p.MatchKeyword(keywordTYPE) {
		return p.parseTypeComment()
	}

	mutation := &ast.Comment{}

	if parseError := p.parseCommentTarget(mutation); parseError != nil {
		return nil, parseError
	}

	mutation.Text = p.parseCommentValue()

	return ast.NewSchemaChange(mutation), nil
}

// parseCommentTarget dispatches COMMENT ON to the appropriate parser.
//
// Takes mutation (*ast.Comment) which receives the target identifiers for the comment.
//
// Returns error when the target identifiers cannot be parsed.
func (p *parser) parseCommentTarget(mutation *ast.Comment) error {
	if p.MatchKeyword(keywordTABLE) {
		return p.parseCommentOnTable(mutation)
	}
	if p.MatchKeyword(keywordCOLUMN) {
		return p.parseCommentOnColumn(mutation)
	}
	if p.MatchKeyword("FUNCTION") || p.MatchKeyword(keywordMACRO) {
		p.MatchKeyword(keywordTABLE)
		return p.parseCommentOnFunction(mutation)
	}
	if p.IsKeyword(keywordSCHEMA) {
		return p.syntaxErrorAt("DuckDB cannot comment on a schema")
	}
	if p.MatchKeyword("VIEW") {
		return p.parseCommentOnTable(mutation)
	}
	for !p.AtEnd() && !p.IsKeyword("IS") {
		p.Advance()
	}
	return nil
}

// parseCommentOnTable parses the relation name for a COMMENT ON TABLE or COMMENT ON VIEW
// statement, a relation the catalogue finds among its tables, then its views.
//
// Takes mutation (*ast.Comment) which receives the schema and relation name.
//
// Returns error when the schema-qualified name cannot be parsed.
func (p *parser) parseCommentOnTable(mutation *ast.Comment) error {
	schema, tableName, nameError := p.parseRelationName()
	if nameError != nil {
		return nameError
	}
	mutation.Object.Schema = schema
	mutation.Object.Name = tableName
	return nil
}

// parseCommentOnColumn parses the column reference for COMMENT ON COLUMN.
//
// Takes mutation (*ast.Comment) which receives the schema, table and column names.
//
// Returns error when the qualified column reference cannot be parsed.
func (p *parser) parseCommentOnColumn(mutation *ast.Comment) error {
	parts, err := dialectkit.ReadQualifiedName(&p.Cursor, tokenDot, p.parseIdentifierOrKeyword, func(count int) bool { return count <= dialectkit.CatalogueRelationParts })
	if err != nil {
		return err
	}
	if parts.Len() == 1 {
		mutation.Column = parts.Part(0).Value
		return nil
	}
	relation := parts.Parent()
	if relation.Len() == dialectkit.CatalogueRelationParts && p.statement.unmodelled == nil {
		p.statement.unmodelled = relation.Unmodelled(p.source)
	}
	mutation.Object.Schema, mutation.Object.Name = relation.LocalPair()
	mutation.Column = parts.Part(parts.Len() - 1).Value
	return nil
}

// parseTypeComment reads a DuckDB type comment. A catalogue-qualified type may belong to
// an attached database whose types the schema source cannot identify.
//
// Returns *ast.SchemaChange which is the comment change, or an unanalysed change for a
// catalogue-qualified type.
// Returns error when the type name cannot be parsed.
func (p *parser) parseTypeComment() (*ast.SchemaChange, error) {
	start := p.Position
	parts, nameError := dialectkit.ReadQualifiedName(&p.Cursor, tokenDot, p.parseIdentifierOrKeyword,
		func(count int) bool { return count < dialectkit.CatalogueRelationParts })
	if nameError != nil {
		return nil, nameError
	}
	target := p.Tokens[start:p.Position]
	mutation := &ast.Comment{}
	mutation.Text = p.parseCommentValue()
	change := ast.NewSchemaChange(mutation)
	if parts.Len() == dialectkit.CatalogueRelationParts {
		change.UnanalysedParts = []ast.Warning{dialectkit.UnresolvedTypeComment(p.source, target)}
		return change, nil
	}
	mutation.Object.Schema, mutation.Object.Name = parts.LocalPair()
	mutation.On = ast.ObjectKindType
	mutation.RequireObject = true
	return change, nil
}

// parseCommentOnFunction parses the function name for COMMENT ON FUNCTION, marking it for
// the catalogue to find, as DuckDB refuses a comment on a function or macro it does not
// hold and on a built-in one.
//
// Takes mutation (*ast.Comment) which receives the schema and function signature.
//
// Returns error when the schema-qualified name cannot be parsed or the argument list is
// unbalanced.
func (p *parser) parseCommentOnFunction(mutation *ast.Comment) error {
	schema, functionName, nameError := p.parseSchemaQualifiedName()
	if nameError != nil {
		return nameError
	}
	mutation.Object.Schema = schema
	mutation.Object.Name = functionName
	mutation.On = ast.ObjectKindFunction
	mutation.RequireObject = true
	return p.skipParenthesisedIfPresent()
}

// parseCommentValue consumes the IS '...' or IS NULL value of a comment.
//
// Returns string which is the comment, or empty for IS NULL, which removes it.
func (p *parser) parseCommentValue() string {
	if !p.MatchKeyword("IS") {
		return ""
	}
	if p.Current().Kind == tokenString {
		comment := p.Current().Value
		p.Advance()
		return comment
	}
	p.MatchKeyword(keywordNULL)
	return ""
}

// parseAlterView parses ALTER VIEW [IF EXISTS] name RENAME TO new_name, the one ALTER
// VIEW form that changes the catalogue. DuckDB cannot move a view to another schema, so
// SET SCHEMA is a syntax error.
//
// Returns *ast.SchemaChange which renames the view, or nil for another action.
// Returns error when the statement says SET SCHEMA or a name cannot be parsed.
func (p *parser) parseAlterView() (*ast.SchemaChange, error) {
	if err := p.expectKeywords("ALTER", "VIEW"); err != nil {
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
	if p.MatchKeyword(keywordSET) {
		return p.parseAlterTableSet()
	}
	if !p.MatchKeyword("RENAME") {
		return nil, nil
	}
	mutation, err := p.parseAlterTableRename(schema, viewName)
	markIfExists(mutation, ifExists)
	return mutation, err
}

// markIfExists marks a mutation and each of its additional mutations as written IF EXISTS
// of the object they act on.
//
// Takes mutation (*ast.SchemaChange) which is the mutation, or nil.
// Takes ifExists (bool) which is true when the statement said IF EXISTS.
func markIfExists(mutation *ast.SchemaChange, ifExists bool) {
	if mutation == nil {
		return
	}
	mutation.SetAlterTableTarget(ifExists, false)
	for _, additional := range mutation.AdditionalMutations {
		additional.SetAlterTableTarget(ifExists, false)
	}
}
