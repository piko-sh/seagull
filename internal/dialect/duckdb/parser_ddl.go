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
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// typeNormaliser narrows column-type parsing to a single dependency, which resolves raw
// SQL type names into structured SQLType values. Dialect satisfies the interface.
type typeNormaliser interface {
	// NormaliseTypeName resolves a raw SQL type name to a structured SQLType.
	//
	// Takes name (string) which is the raw type name as written.
	// Takes modifiers (...int) which holds the numeric type modifiers, such as precision and
	// scale.
	//
	// Returns sqlmodel.SQLType which is the normalised type.
	NormaliseTypeName(name string, modifiers ...int) sqlmodel.SQLType
}

// tableBody accumulates the elements of a CREATE TABLE body.
type tableBody struct {
	// columns holds the columns in declaration order.
	columns []sqlmodel.Column

	// columnPrimaryKey holds the columns declared PRIMARY KEY on their own definition.
	columnPrimaryKey []string

	// tablePrimaryKey holds the columns of a table-level PRIMARY KEY constraint.
	tablePrimaryKey []string

	// constraints holds the table-level constraints other than the primary key.
	constraints []sqlmodel.Constraint
}

// parseCreateTable parses a CREATE [OR REPLACE] [TEMP] TABLE statement into a mutation.
//
// CREATE OR REPLACE TABLE drops any existing table of the same name before creating the
// new one, so the mutation is a drop with the create as its follow-up.
//
// Takes engine (typeNormaliser) which resolves raw column type names.
//
// Returns *ast.SchemaChange which describes the table to create, including columns,
// primary key, and constraints.
// Returns error when the table name or body cannot be parsed.
func (p *parser) parseCreateTable(engine typeNormaliser) (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}

	replaceExisting := p.skipOrReplace()

	p.MatchKeyword("TEMP")
	p.MatchKeyword("TEMPORARY")
	if _, err := p.ExpectKeyword(keywordTABLE); err != nil {
		return nil, err
	}

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	schema, tableName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}
	if word := p.Tokens[p.Position-1].Keyword(tokenIdentifier); p.reservedNames.RefusesTable(word) {
		return nil, dialectkit.NewParseError(p.Tokens[p.Position-1], dialectkit.ReservedNameMessage(word, "table"))
	}

	create, createError := p.parseCreateTableDefinition(engine, schema, tableName)
	if create != nil {
		create.CreatedTable().IfNotExists = ifNotExists
	}
	if createError != nil || !replaceExisting {
		return create, createError
	}

	drop := ast.NewDropTable(sqlmodel.TableName{Schema: schema, Name: tableName}, true)
	drop.AdditionalMutations = []*ast.SchemaChange{create}
	return drop, nil
}

// parseCreateTableDefinition parses an AS query or parenthesised column and constraint
// list following the table name in a CREATE TABLE statement.
//
// Takes engine (typeNormaliser) which resolves raw column type names.
// Takes schema (string) which is the table's schema, or empty for the default.
// Takes tableName (string) which is the table's name.
//
// Returns *ast.SchemaChange which describes the table to create.
// Returns error when the body cannot be parsed.
func (p *parser) parseCreateTableDefinition(
	engine typeNormaliser,
	schema, tableName string,
) (*ast.SchemaChange, error) {
	if p.MatchKeyword(keywordAS) {
		analysis, unanalysed, err := p.analyseQueryBody("the table's query")
		if err != nil {
			return nil, err
		}
		tableOp := ast.NewCreateTable(sqlmodel.TableName{Schema: schema, Name: tableName})
		mutation := changeWithUnanalysedBody(ast.NewSchemaChange(tableOp), unanalysed)
		mutation.CreatedTable().Definition = analysis
		return mutation, nil
	}

	if p.Current().Kind != tokenLeftParen {
		return nil, p.syntaxErrorAt("expected '(' or AS after the table name")
	}
	p.Advance()

	columns, primaryKeyColumns, constraints, bodyError := p.parseCreateTableBody(engine)
	if bodyError != nil {
		return nil, bodyError
	}

	if p.Current().Kind != tokenRightParen {
		return nil, p.syntaxErrorAt("expected ')' to close the table definition")
	}
	p.Advance()

	if err := p.requireEnd(); err != nil {
		return nil, err
	}

	tableOp := ast.NewCreateTable(sqlmodel.TableName{Schema: schema, Name: tableName})
	tableOp.Columns = columns
	tableOp.Constraints = constraints
	tableOp.PrimaryKey = primaryKeyColumns
	return ast.NewSchemaChange(tableOp), nil
}

// parseCreateTableBody walks the parenthesised column and constraint list of a CREATE
// TABLE statement. Each element must be followed by a comma or the closing parenthesis,
// so a clause the parser does not know fails the statement instead of being read as a
// further column.
//
// Takes engine (typeNormaliser) which resolves raw column type names.
//
// Returns []sqlmodel.Column which is the parsed column list.
// Returns []string which is the primary key column list, derived from either column-level
// PRIMARY KEY or a table-level constraint.
// Returns []sqlmodel.Constraint which is the list of table-level constraints other than
// the primary key.
// Returns error when a column or constraint cannot be parsed.
func (p *parser) parseCreateTableBody(
	engine typeNormaliser,
) ([]sqlmodel.Column, []string, []sqlmodel.Constraint, error) {
	var body tableBody

	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		if err := p.parseTableElement(engine, &body); err != nil {
			return nil, nil, nil, err
		}
		if err := p.requireElementSeparator(); err != nil {
			return nil, nil, nil, err
		}
	}

	primaryKeyColumns := body.columnPrimaryKey
	if len(body.tablePrimaryKey) > 0 {
		primaryKeyColumns = body.tablePrimaryKey
		for index := range body.columns {
			if slices.Contains(body.tablePrimaryKey, body.columns[index].Name) {
				body.columns[index].Nullable = false
			}
		}
	}

	return body.columns, primaryKeyColumns, body.constraints, nil
}

// parseTableElement parses one element of a CREATE TABLE body, either a table constraint
// or a column definition.
//
// Takes engine (typeNormaliser) which resolves raw column type names.
// Takes body (*tableBody) which receives the element.
//
// Returns error when the element cannot be parsed.
func (p *parser) parseTableElement(engine typeNormaliser, body *tableBody) error {
	if p.isDuckDBTableConstraint() {
		constraintPrimaryKey, constraint, err := p.parseDuckDBTableConstraint()
		if err != nil {
			return err
		}
		body.tablePrimaryKey = appendConstraintPrimaryKey(body.tablePrimaryKey, constraintPrimaryKey)
		body.constraints = appendConstraint(body.constraints, constraint)
		return nil
	}
	column, columnPrimaryKey, err := p.parseDuckDBColumnDefinition(engine)
	if err != nil {
		return err
	}
	body.columns = append(body.columns, column)
	if columnPrimaryKey {
		body.columnPrimaryKey = append(body.columnPrimaryKey, column.Name)
	}
	return nil
}

// requireElementSeparator consumes the comma after a table element, and records a syntax
// error naming the token when neither a comma nor the closing parenthesis follows it.
//
// Returns error when the element is followed by anything else.
func (p *parser) requireElementSeparator() error {
	if p.Current().Kind == tokenComma {
		p.Advance()
		return nil
	}
	if p.Current().Kind == tokenRightParen {
		return nil
	}
	return p.syntaxErrorAt("expected ',' or ')' after the table element")
}

// parseDuckDBColumnDefinition parses a single column definition, including its type,
// array suffix, and constraint suffixes.
//
// Takes engine (typeNormaliser) which resolves the raw type name.
//
// Returns sqlmodel.Column which is the parsed column descriptor.
// Returns bool which is true when the column-level PRIMARY KEY constraint applied to this
// column.
// Returns error when the column name cannot be parsed.
func (p *parser) parseDuckDBColumnDefinition(engine typeNormaliser) (sqlmodel.Column, bool, error) {
	if word := p.Current().Keyword(tokenIdentifier); p.reservedNames.RefusesColumnDefinition(word, p.Peek().Kind == tokenLeftParen) {
		err := p.syntaxErrorAt(dialectkit.ReservedNameMessage(word, "column"))
		p.recordSyntaxError(err)
		return sqlmodel.Column{}, false, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		p.recordSyntaxError(err)
		return sqlmodel.Column{}, false, err
	}

	sqlType, arrayDimensions := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), 0
	if !p.IsKeyword(keywordAS, keywordGENERATED) {
		sqlType, arrayDimensions = p.parseColumnType(engine)
	}

	column := sqlmodel.NewColumn(name, sqlType, true)
	column.IsArray = arrayDimensions > 0
	column.ArrayDimensions = arrayDimensions

	isPrimaryKey, constraintError := p.parseColumnConstraints(&column)
	if constraintError != nil {
		return sqlmodel.Column{}, false, constraintError
	}

	return column, isPrimaryKey, nil
}

// parseColumnConstraints reads zero or more column-level constraint suffixes, mutating
// column in place.
//
// Takes column (*sqlmodel.Column) which receives nullability, default, and generated
// state.
//
// Returns bool which is true when a PRIMARY KEY suffix was seen.
// Returns error when a constraint is malformed.
func (p *parser) parseColumnConstraints(column *sqlmodel.Column) (bool, error) {
	isPrimaryKey := false

	for !p.AtEnd() && p.Current().Kind != tokenComma && p.Current().Kind != tokenRightParen {
		primary, handled, err := p.parseOneDuckDBColumnConstraint(column)
		if err != nil {
			return false, err
		}
		if primary {
			isPrimaryKey = true
		}
		if !handled {
			break
		}
	}

	return isPrimaryKey, nil
}

// parseOneDuckDBColumnConstraint consumes one column-level constraint when the current
// token introduces one.
//
// Takes column (*sqlmodel.Column) which is mutated according to the constraint.
//
// Returns isPrimary (bool) which is true when PRIMARY KEY was seen.
// Returns handled (bool) which is true when a constraint was consumed.
// Returns err (error) when the constraint is malformed.
func (p *parser) parseOneDuckDBColumnConstraint(column *sqlmodel.Column) (isPrimary bool, handled bool, err error) {
	if p.MatchKeyword(keywordPRIMARY) {
		if _, err := p.ExpectKeyword(keywordKEY); err != nil {
			p.recordSyntaxError(err)
			return false, false, err
		}
		column.Nullable = false
		return true, true, nil
	}

	if p.MatchKeyword(keywordNOT) {
		if _, err := p.ExpectKeyword(keywordNULL); err != nil {
			p.recordSyntaxError(err)
			return false, false, err
		}
		column.Nullable = false
		return false, true, nil
	}

	if p.MatchKeyword(keywordAS) {
		return false, true, p.parseGeneratedExpression(column)
	}

	if p.MatchKeyword(keywordNULL) {
		column.Nullable = true
		return false, true, nil
	}

	if p.MatchKeyword(keywordUNIQUE) {
		return false, true, nil
	}

	if p.MatchKeyword(keywordCHECK) {
		return false, true, p.skipParenthesised()
	}

	if p.MatchKeyword(keywordDEFAULT) {
		column.HasDefault = true
		return false, true, p.skipDuckDBDefaultValue()
	}

	handled, err = p.parseDuckDBSecondaryConstraint(column)
	return false, handled, err
}

// skipParenthesisedIfPresent consumes a balanced parenthesised group when the current
// token opens one.
//
// Returns error when the group is unbalanced.
func (p *parser) skipParenthesisedIfPresent() error {
	if p.Current().Kind != tokenLeftParen {
		return nil
	}
	return p.skipParenthesised()
}

// parseDuckDBSecondaryConstraint handles the less common column-level constraints
// (REFERENCES, GENERATED, COLLATE, CONSTRAINT).
//
// Takes column (*sqlmodel.Column) which is mutated as appropriate.
//
// Returns bool which is true when a constraint was consumed.
// Returns error when the constraint is malformed.
func (p *parser) parseDuckDBSecondaryConstraint(column *sqlmodel.Column) (bool, error) {
	if p.MatchKeyword(keywordREFERENCES) {
		return true, p.skipDuckDBForeignKeyClause()
	}

	if p.MatchKeyword(keywordGENERATED) {
		return true, p.parseGeneratedClause(column)
	}

	if p.MatchKeyword("COLLATE") {
		p.Advance()
		return true, nil
	}

	if p.MatchKeyword(keywordCONSTRAINT) {
		p.Advance()
		return true, nil
	}

	return false, nil
}

// parseGeneratedClause parses the GENERATED ALWAYS or GENERATED BY DEFAULT clause on a
// column.
//
// Takes column (*sqlmodel.Column) which is mutated when a generated or identity clause is
// recognised.
//
// Returns error when a parenthesised option or expression is unbalanced.
func (p *parser) parseGeneratedClause(column *sqlmodel.Column) error {
	if p.MatchKeyword("ALWAYS") {
		return p.parseGeneratedAlways(column)
	}
	if p.MatchKeyword(keywordBY) {
		p.MatchKeyword(keywordDEFAULT)
		p.MatchKeyword(keywordAS)
		p.MatchKeyword("IDENTITY")
		column.HasDefault = true
		return p.skipParenthesisedIfPresent()
	}
	return nil
}

// parseGeneratedAlways parses the body of a GENERATED ALWAYS AS clause, recognising both
// identity and stored expression variants.
//
// Takes column (*sqlmodel.Column) which receives the identity or generated state.
//
// Returns error when a parenthesised option or expression is unbalanced.
func (p *parser) parseGeneratedAlways(column *sqlmodel.Column) error {
	if !p.MatchKeyword(keywordAS) {
		return nil
	}
	if p.MatchKeyword("IDENTITY") {
		column.HasDefault = true
		return p.skipParenthesisedIfPresent()
	}
	return p.parseGeneratedExpression(column)
}

// parseGeneratedExpression parses the parenthesised expression of a generated column,
// written GENERATED ALWAYS AS (expression) or AS (expression), and its optional VIRTUAL
// or STORED.
//
// Takes column (*sqlmodel.Column) which is marked as generated.
//
// Returns error when the expression is missing or unbalanced.
func (p *parser) parseGeneratedExpression(column *sqlmodel.Column) error {
	if err := p.skipParenthesised(); err != nil {
		p.recordSyntaxError(err)
		return err
	}
	column.IsGenerated = true
	column.GeneratedKind = sqlmodel.GeneratedKindVirtual
	if p.MatchKeyword("STORED") {
		column.GeneratedKind = sqlmodel.GeneratedKindStored
	} else {
		p.MatchKeyword("VIRTUAL")
	}
	return nil
}

// parseColumnType reads a column's type, transparently unwrapping a leading SETOF
// keyword.
//
// A type that, with the array dimensions written after it, nests sqlmodel.MaxTypeDepth
// levels or more records a limit error at its first token, so a type no reader of the
// catalogue can walk whole fails its statement.
//
// Takes engine (typeNormaliser) which resolves the raw type name.
//
// Returns sqlmodel.SQLType which is the parsed type.
// Returns int which is the array dimension count appended via [] or [N] suffixes.
func (p *parser) parseColumnType(engine typeNormaliser) (sqlmodel.SQLType, int) {
	outermost := p.typeDepth == 0
	p.MatchKeyword("SETOF")
	first := p.Current()
	sqlType, dimensions := p.parseColumnTypeInner(engine)
	if outermost {
		p.refuseTypeTooDeep(first, sqlType, dimensions)
	}
	return sqlType, dimensions
}

// refuseTypeTooDeep records a limit error at a type's first token when the type, wrapped
// in a list for each array dimension written after it, nests sqlmodel.MaxTypeDepth levels
// or more.
//
// Takes first (token) which is the type's first token.
// Takes sqlType (sqlmodel.SQLType) which is the type.
// Takes dimensions (int) which is the number of array dimensions written after it.
func (p *parser) refuseTypeTooDeep(first token, sqlType sqlmodel.SQLType, dimensions int) {
	if sqlmodel.TypeTooDeep(new(functionArgumentArrayType(sqlType, dimensions))) {
		p.recordSyntaxError(typeDepthError(first))
	}
}

// parseColumnTypeInner does the bulk of column-type parsing, handling compound types,
// schema-qualified names, multi-word built-ins, and type modifiers.
//
// A type is required, so a caller where one may be left out, such as a generated column's
// definition, does not call it. When no type name follows, a syntax error is recorded.
//
// Takes engine (typeNormaliser) which resolves the raw type name.
//
// Returns sqlmodel.SQLType which is the parsed type, or an unknown type when none
// follows.
// Returns int which is the array dimension count parsed from [] or [N] suffixes.
func (p *parser) parseColumnTypeInner(engine typeNormaliser) (sqlmodel.SQLType, int) {
	if p.typeDepth >= p.maxParseDepth {
		p.recordSyntaxError(dialectkit.DepthError(p.maxParseDepth))
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), 0
	}
	if p.typeDepth >= sqlmodel.MaxTypeDepth {
		p.recordSyntaxError(typeDepthError(p.Current()))
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), 0
	}
	p.typeDepth++
	defer func() { p.typeDepth-- }()

	if p.Current().Kind != tokenIdentifier || p.isDuckDBColumnConstraintKeyword() {
		p.recordSyntaxError(dialectkit.NewParseError(p.Current(), "expected a type"))
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), 0
	}

	firstWord := p.Advance().Value
	lower := strings.ToLower(firstWord)

	if p.Current().Kind == tokenLeftParen {
		if compoundType, isCompound := p.tryParseCompoundType(engine, lower); isCompound {
			arrayDimensions := p.parseArrayDimensions()
			return compoundType, arrayDimensions
		}
	}

	typeSchema := ""
	if p.Current().Kind == tokenDot && !isMultiWordTypePrefix(lower) {
		p.Advance()
		qualifiedName, qualifiedError := p.parseIdentifierOrKeyword()
		if qualifiedError != nil {
			return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, lower), 0
		}
		typeSchema = firstWord
		firstWord = qualifiedName
		lower = strings.ToLower(firstWord)
	}

	fullName := lower
	if isMultiWordTypePrefix(lower) {
		fullName = p.consumeMultiWordType(lower)
	}

	var modifiers []int
	if p.Current().Kind == tokenLeftParen {
		modifiers = p.parseTypeModifiers()
	}

	arrayDimensions := p.parseArrayDimensions()

	sqlType := engine.NormaliseTypeName(fullName, modifiers...)
	if typeSchema != "" {
		sqlType.Schema = typeSchema
	}

	return sqlType, arrayDimensions
}

// parseArrayDimensions counts consecutive [] or [N] suffixes after a type name.
//
// More than maxArrayDimensions suffixes records a dialectkit.ErrParseDepth error and the
// count stops at the cap, so a hostile `[][][]...` suffix cannot build ever-deeper
// wrapped types.
//
// Returns int which is the number of array dimensions consumed, at most
// maxArrayDimensions.
func (p *parser) parseArrayDimensions() int {
	dimensions := 0
	for p.Current().Kind == tokenLeftBracket {
		p.Advance()
		if p.Current().Kind == tokenNumber {
			p.Advance()
		}
		if p.Current().Kind == tokenRightBracket {
			p.Advance()
		}
		if dimensions == maxArrayDimensions {
			p.recordSyntaxError(dialectkit.DepthError(maxArrayDimensions))
			continue
		}
		dimensions++
	}
	return dimensions
}

// consumeMultiWordType reads the trailing keywords of a multi-word built-in type.
//
// Takes lower (string) which is the first keyword lower-cased.
//
// Returns string which is the full canonical type spelling such as "double precision" or
// "timestamp with time zone".
func (p *parser) consumeMultiWordType(lower string) string {
	switch lower {
	case "double":
		if p.MatchKeyword("PRECISION") {
			return "double precision"
		}
		return lower

	case "character":
		if p.MatchKeyword("VARYING") {
			return "character varying"
		}
		return "character"

	case "timestamp":
		return p.consumeTemporalZoneSuffix("timestamp")

	case "time":
		return p.consumeTemporalZoneSuffix("time")
	}

	return lower
}

// consumeTemporalZoneSuffix reads an optional WITH/WITHOUT TIME ZONE suffix following a
// temporal type keyword.
//
// Takes base (string) which is the base type name to extend.
//
// Returns string which is base, possibly extended with the zone suffix.
func (p *parser) consumeTemporalZoneSuffix(base string) string {
	if p.MatchKeyword(keywordWITH) {
		p.MatchKeyword(keywordTIME)
		p.MatchKeyword(keywordZONE)
		return base + " with time zone"
	}
	if p.MatchKeyword("WITHOUT") {
		p.MatchKeyword(keywordTIME)
		p.MatchKeyword(keywordZONE)
		return base + " without time zone"
	}
	return base
}

// parseTypeModifiers reads the parenthesised numeric modifier list of a type, such as the
// (10, 2) on numeric(10, 2).
//
// Returns []int which is the parsed modifier list, or nil when no parenthesised group is
// present.
func (p *parser) parseTypeModifiers() []int {
	if p.Current().Kind != tokenLeftParen {
		return nil
	}
	p.Advance()

	var modifiers []int
	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		if p.Current().Kind == tokenNumber {
			if value, usable := parseModifierValue(p.Current().Value); usable {
				modifiers = append(modifiers, value)
			}
		}
		p.Advance()
	}
	if p.Current().Kind == tokenRightParen {
		p.Advance()
	}

	return modifiers
}

// isDuckDBColumnConstraintKeyword reports whether the current token introduces a
// column-level constraint.
//
// Returns bool which is true when the token matches any column constraint keyword
// recognised by the parser.
func (p *parser) isDuckDBColumnConstraintKeyword() bool {
	return p.IsKeyword(keywordPRIMARY, keywordNOT, keywordNULL, keywordUNIQUE, keywordCHECK, keywordDEFAULT,
		"COLLATE", keywordREFERENCES, keywordGENERATED, keywordCONSTRAINT)
}

// isDuckDBTableConstraint reports whether the current token starts a table-level
// constraint declaration.
//
// Returns bool which is true for CONSTRAINT, PRIMARY KEY, UNIQUE (with open paren),
// CHECK, or FOREIGN KEY.
func (p *parser) isDuckDBTableConstraint() bool {
	if p.IsKeyword(keywordCONSTRAINT) {
		return true
	}

	if p.IsKeyword(keywordPRIMARY) && p.Peek().Kind == tokenIdentifier && p.Peek().IsKeyword(tokenIdentifier, keywordKEY) {
		return true
	}

	if p.IsKeyword(keywordUNIQUE) && p.Peek().Kind == tokenLeftParen {
		return true
	}

	if p.IsKeyword(keywordCHECK) {
		return true
	}

	return p.IsKeyword("FOREIGN") && p.Peek().IsKeyword(tokenIdentifier, keywordKEY)
}

// parseDuckDBTableConstraint parses one table-level constraint and returns either its
// primary key columns or the constraint record.
//
// Returns []string which is the primary key column list when the constraint is a PRIMARY
// KEY, else nil.
// Returns *sqlmodel.Constraint which is the parsed constraint for UNIQUE, CHECK, or
// FOREIGN KEY, else nil.
// Returns error when sub-parsing fails.
func (p *parser) parseDuckDBTableConstraint() ([]string, *sqlmodel.Constraint, error) {
	constraintName := p.parseOptionalConstraintName()

	if p.MatchKeyword(keywordPRIMARY) {
		return p.parseTablePrimaryKey()
	}
	if p.MatchKeyword(keywordUNIQUE) {
		return p.parseTableUnique(constraintName)
	}
	if p.MatchKeyword(keywordCHECK) {
		return p.parseTableCheck(constraintName)
	}
	if p.MatchKeyword("FOREIGN") {
		return p.parseTableForeignKey(constraintName)
	}

	p.Advance()
	return nil, nil, nil
}

// parseOptionalConstraintName consumes an optional CONSTRAINT name prefix.
//
// Returns string which is the constraint name when present, else empty.
func (p *parser) parseOptionalConstraintName() string {
	if !p.MatchKeyword(keywordCONSTRAINT) {
		return ""
	}
	name, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return ""
	}
	return name
}

// parseTablePrimaryKey parses a table-level PRIMARY KEY constraint.
//
// Returns []string which is the primary key column list.
// Returns *sqlmodel.Constraint which is always nil for the primary key constraint kind.
// Returns error when the column list cannot be parsed.
func (p *parser) parseTablePrimaryKey() ([]string, *sqlmodel.Constraint, error) {
	p.MatchKeyword(keywordKEY)
	if p.Current().Kind != tokenLeftParen {
		return nil, nil, dialectkit.NewParseError(p.Current(), "expected '(' after PRIMARY KEY")
	}
	columns, err := p.parseDuckDBColumnList()
	if err != nil {
		return nil, nil, err
	}
	return columns, nil, nil
}

// parseTableUnique parses a table-level UNIQUE constraint.
//
// Takes constraintName (string) which is the optional CONSTRAINT prefix name.
//
// Returns []string which is always nil because UNIQUE columns live on the constraint
// record.
// Returns *sqlmodel.Constraint which is the parsed UNIQUE constraint, or nil when no
// column list follows.
// Returns error when the column list cannot be parsed.
func (p *parser) parseTableUnique(constraintName string) ([]string, *sqlmodel.Constraint, error) {
	if p.Current().Kind != tokenLeftParen {
		return nil, nil, nil
	}
	columns, columnError := p.parseDuckDBColumnList()
	if columnError != nil {
		return nil, nil, columnError
	}
	return nil, &sqlmodel.Constraint{
		Name:           constraintName,
		Kind:           sqlmodel.ConstraintUnique,
		Columns:        columns,
		ForeignTable:   "",
		ForeignColumns: nil,
		Origin:         sqlmodel.MigrationOrigin{},
	}, nil
}

// parseTableCheck parses a table-level CHECK constraint and skips its expression.
//
// Takes constraintName (string) which is the optional CONSTRAINT prefix name.
//
// Returns []string which is always nil for CHECK constraints.
// Returns *sqlmodel.Constraint which is the CHECK constraint record.
// Returns error when the CHECK expression is unbalanced.
func (p *parser) parseTableCheck(constraintName string) ([]string, *sqlmodel.Constraint, error) {
	if err := p.skipParenthesisedIfPresent(); err != nil {
		return nil, nil, err
	}
	return nil, &sqlmodel.Constraint{
		Name:           constraintName,
		Kind:           sqlmodel.ConstraintCheck,
		ForeignTable:   "",
		Columns:        nil,
		ForeignColumns: nil,
		Origin:         sqlmodel.MigrationOrigin{},
	}, nil
}

// parseTableForeignKey parses a table-level FOREIGN KEY constraint.
//
// Takes constraintName (string) which is the optional CONSTRAINT prefix name.
//
// Returns []string which is always nil for foreign key constraints.
// Returns *sqlmodel.Constraint which is the foreign key constraint record including the
// referenced table and columns.
// Returns error when sub-parsing fails.
func (p *parser) parseTableForeignKey(constraintName string) ([]string, *sqlmodel.Constraint, error) {
	p.MatchKeyword(keywordKEY)
	var columns []string
	if p.Current().Kind == tokenLeftParen {
		parsed, columnError := p.parseDuckDBColumnList()
		if columnError != nil {
			return nil, nil, columnError
		}
		columns = parsed
	}
	foreignTable, foreignColumns, referenceError := p.parseDuckDBForeignKeyReference()
	if referenceError != nil {
		return nil, nil, referenceError
	}
	return nil, &sqlmodel.Constraint{
		Name:           constraintName,
		Kind:           sqlmodel.ConstraintForeignKey,
		Columns:        columns,
		ForeignTable:   foreignTable,
		ForeignColumns: foreignColumns,
		Origin:         sqlmodel.MigrationOrigin{},
	}, nil
}

// parseDuckDBForeignKeyReference parses the REFERENCES clause that follows a FOREIGN KEY
// column list.
//
// Returns string which is the referenced table name, or empty when the reference cannot
// be parsed.
// Returns []string which is the referenced column list, or nil when none was given.
// Returns error when the trailing clause is malformed.
func (p *parser) parseDuckDBForeignKeyReference() (string, []string, error) {
	if !p.MatchKeyword(keywordREFERENCES) {
		return "", nil, p.skipDuckDBForeignKeyClause()
	}
	_, tableName, nameError := p.parseRelationName()
	if nameError != nil {
		return "", nil, nil
	}
	var columns []string
	if p.Current().Kind == tokenLeftParen {
		parsed, columnError := p.parseDuckDBColumnList()
		if columnError != nil {
			return tableName, nil, nil
		}
		columns = parsed
	}
	return tableName, columns, p.skipDuckDBForeignKeyClause()
}

// parseDuckDBColumnList parses a parenthesised, comma-separated list of column names with
// optional ordering and COLLATE clauses.
//
// Returns []string which is the parsed column name list.
// Returns error when no opening parenthesis is found or a name cannot be parsed.
func (p *parser) parseDuckDBColumnList() ([]string, error) {
	if p.Current().Kind != tokenLeftParen {
		return nil, dialectkit.NewParseError(p.Current(), "expected '('")
	}
	p.Advance()

	var columns []string
	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		name, err := p.parseIdentifierOrKeyword()
		if err != nil {
			return nil, err
		}
		columns = append(columns, name)

		p.MatchKeyword(keywordASC)
		p.MatchKeyword(keywordDESC)
		if p.MatchKeyword("COLLATE") {
			p.Advance()
		}

		if p.Current().Kind == tokenComma {
			p.Advance()
		}
	}

	if p.Current().Kind == tokenRightParen {
		p.Advance()
	}

	return columns, nil
}

// skipDuckDBDefaultValue advances past the expression following DEFAULT, stopping at a
// top-level comma or the next constraint keyword.
//
// Returns error when a parenthesised default is unbalanced.
func (p *parser) skipDuckDBDefaultValue() error {
	if p.Current().Kind == tokenLeftParen {
		return p.skipParenthesised()
	}

	depth := 0
	for !p.AtEnd() {
		if p.Current().Kind == tokenLeftParen {
			depth++
			p.Advance()
			continue
		}
		if p.Current().Kind == tokenRightParen {
			if depth == 0 {
				return nil
			}
			depth--
			p.Advance()
			continue
		}
		if depth == 0 && p.Current().Kind == tokenComma {
			return nil
		}
		if depth == 0 && p.isDuckDBColumnConstraintKeyword() {
			return nil
		}
		p.Advance()
	}
	return nil
}

// skipDuckDBForeignKeyClause skips the optional REFERENCES tail and trailing
// ON/MATCH/DEFERRABLE/INITIALLY modifier clauses.
//
// Returns error when the referenced name or column list is malformed.
func (p *parser) skipDuckDBForeignKeyClause() error {
	if p.Current().Kind == tokenIdentifier && !p.isDuckDBForeignKeyActionKeyword() {
		if _, _, err := p.parseRelationName(); err != nil {
			return err
		}
	}
	if err := p.skipParenthesisedIfPresent(); err != nil {
		return err
	}
	for p.MatchKeyword(keywordON) || p.MatchKeyword("MATCH") || p.MatchKeyword(keywordNOT) ||
		p.MatchKeyword("DEFERRABLE") || p.MatchKeyword("INITIALLY") {
		for !p.AtEnd() && p.Current().Kind != tokenComma && p.Current().Kind != tokenRightParen &&
			!p.isDuckDBForeignKeyActionKeyword() {
			p.Advance()
		}
	}
	return nil
}

// isDuckDBForeignKeyActionKeyword reports whether the current token begins (or
// terminates) a foreign-key action clause. Used by skipDuckDBForeignKeyClause to
// recognise the boundary between the REFERENCES <table>(cols) prefix and the ON / MATCH /
// NOT / DEFERRABLE / INITIALLY action clauses that may follow it.
//
// Returns bool which is true when the current keyword starts a FK action clause.
func (p *parser) isDuckDBForeignKeyActionKeyword() bool {
	return p.IsKeyword(keywordON, "MATCH", keywordNOT, "DEFERRABLE", "INITIALLY")
}

// parseDropTable parses a DROP TABLE statement into a mutation.
//
// Returns *ast.SchemaChange which describes the table to drop.
// Returns error when the table name cannot be parsed.
func (p *parser) parseDropTable() (*ast.SchemaChange, error) {
	if err := p.expectKeywords(keywordDROP, keywordTABLE); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	schema, tableName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}

	p.MatchKeyword(keywordCASCADE)
	p.MatchKeyword(keywordRESTRICT)

	return ast.NewDropTable(sqlmodel.TableName{Schema: schema, Name: tableName}, ifExists), nil
}

// parseCreateView parses a CREATE VIEW statement and analyses the view body when AS is
// present. DuckDB has no materialized views, so CREATE MATERIALIZED VIEW is a syntax
// error.
//
// Returns *ast.SchemaChange which describes the view to create, including its analysed
// query when one is available.
// Returns error when the statement creates a materialized view, or the view name or
// column list cannot be parsed.
func (p *parser) parseCreateView() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}

	replaces := p.skipOrReplace()

	p.MatchKeyword("TEMP")
	p.MatchKeyword("TEMPORARY")

	if p.IsKeyword("MATERIALIZED") {
		return nil, p.syntaxErrorAt("DuckDB has no materialized views")
	}
	if _, err := p.ExpectKeyword("VIEW"); err != nil {
		return nil, err
	}

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	schema, viewName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}

	var columnNames []string
	if p.Current().Kind == tokenLeftParen {
		names, listError := p.parseDuckDBColumnList()
		if listError != nil {
			return nil, listError
		}
		columnNames = names
	}

	view := ast.NewCreateView(sqlmodel.TableName{Schema: schema, Name: viewName})
	view.IfNotExists = ifNotExists
	view.Replaces = replaces
	mutation := ast.NewSchemaChange(view)

	if p.MatchKeyword(keywordAS) {
		analysis, unanalysed, bodyError := p.analyseViewBody(columnNames)
		if bodyError != nil {
			return nil, bodyError
		}
		view.Definition = analysis
		changeWithUnanalysedBody(mutation, unanalysed)
	}

	view.Columns = dialectkit.ColumnsFromNames(columnNames)

	return mutation, nil
}

// skipOrReplace consumes an optional OR REPLACE prefix.
//
// Returns bool which is true when OR REPLACE was present.
func (p *parser) skipOrReplace() bool {
	if !p.MatchKeyword("OR") {
		return false
	}
	p.MatchKeyword("REPLACE")
	return true
}

// skipTemporary consumes an optional TEMP or TEMPORARY modifier.
func (p *parser) skipTemporary() {
	if !p.MatchKeyword("TEMP") {
		p.MatchKeyword("TEMPORARY")
	}
}

// parseInstall reads INSTALL name [FROM repository] [VERSION 'version'], which changes
// nothing the catalogue holds. The name may be a path in quotes.
//
// Returns error when the name, repository or version is missing.
func (p *parser) parseInstall() error {
	if _, err := p.ExpectKeyword(keywordINSTALL); err != nil {
		return err
	}
	if _, err := p.parseIdentifierOrKeyword(); err != nil {
		return err
	}
	if p.MatchKeyword(keywordFROM) {
		if _, err := p.parseIdentifierOrKeyword(); err != nil {
			return err
		}
	}
	if p.MatchKeyword("VERSION") {
		if _, err := p.parseIdentifierOrKeyword(); err != nil {
			return err
		}
	}
	return nil
}

// parseLoad reads LOAD name, which changes nothing the catalogue holds. The name may be a
// path in quotes.
//
// Returns error when the name is missing.
func (p *parser) parseLoad() error {
	if _, err := p.ExpectKeyword(keywordLOAD); err != nil {
		return err
	}
	_, err := p.parseIdentifierOrKeyword()
	return err
}

// expectKeywords consumes each keyword in order, failing at the first mismatch.
//
// Takes keywords (...string) which are the keywords that must follow, in order.
//
// Returns error when a token does not match its expected keyword.
func (p *parser) expectKeywords(keywords ...string) error {
	for _, keyword := range keywords {
		if _, err := p.ExpectKeyword(keyword); err != nil {
			return err
		}
	}
	return nil
}

// parseDropView parses a DROP VIEW statement into a mutation.
//
// Returns *ast.SchemaChange which describes the drop.
// Returns error when the view name cannot be parsed.
func (p *parser) parseDropView() (*ast.SchemaChange, error) {
	if err := p.expectKeywords(keywordDROP, "VIEW"); err != nil {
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
	p.MatchKeyword(keywordCASCADE)
	p.MatchKeyword(keywordRESTRICT)

	return ast.NewDropView(sqlmodel.TableName{Schema: schema, Name: viewName}, ifExists), nil
}

// appendConstraintPrimaryKey replaces existing when candidate has columns, mirroring
// "last declared wins" semantics.
//
// Takes existing ([]string) which is the current primary key column list.
// Takes candidate ([]string) which is the columns from a newly parsed constraint.
//
// Returns []string which is candidate when non-empty, else existing.
func appendConstraintPrimaryKey(existing, candidate []string) []string {
	if len(candidate) > 0 {
		return candidate
	}
	return existing
}

// appendConstraint appends constraint to constraints when non-nil.
//
// Takes constraints ([]sqlmodel.Constraint) which is the existing constraint list.
// Takes constraint (*sqlmodel.Constraint) which is the newly parsed constraint or nil.
//
// Returns []sqlmodel.Constraint which is the updated list.
func appendConstraint(constraints []sqlmodel.Constraint, constraint *sqlmodel.Constraint) []sqlmodel.Constraint {
	if constraint != nil {
		return append(constraints, *constraint)
	}
	return constraints
}

// isMultiWordTypePrefix reports whether lower introduces a built-in type spelled across
// several keywords.
//
// Takes lower (string) which is the candidate first keyword lower-cased.
//
// Returns bool which is true for double, character, timestamp, time.
func isMultiWordTypePrefix(lower string) bool {
	switch lower {
	case "double", "character", "timestamp", "time":
		return true
	}
	return false
}

// parseModifierValue parses a numeric modifier literal into a bounded integer.
//
// Takes literal (string) which is the raw numeric token value.
//
// Returns int which is the parsed modifier value when usable.
// Returns bool which is true when the literal is a plain decimal integer that fits
// without overflow, and false when it should be skipped (non-integer form or out of
// range).
func parseModifierValue(literal string) (int, bool) {
	value, err := strconv.Atoi(literal)
	if err != nil {
		return 0, false
	}
	return value, true
}
