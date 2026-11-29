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
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// keywordPROCEDURE introduces a procedure declaration or removal.
	keywordPROCEDURE = "PROCEDURE"

	// maxReturnsTableColumns is the most fields a composite type, and the most columns a
	// CREATE FUNCTION ... RETURNS TABLE(...), may declare.
	//
	// PostgreSQL caps composite types at 1664 attributes, so a statement declaring more
	// cannot describe a real schema. It fails at the first field past the cap rather than
	// being kept in part.
	maxReturnsTableColumns = 1664
)

// functionArgumentMode is the parameter mode a CREATE FUNCTION argument declares.
type functionArgumentMode uint8

const (
	// functionArgumentModeIn is an input-only parameter, the default when no mode is given.
	functionArgumentModeIn functionArgumentMode = iota

	// functionArgumentModeOut identifies an output-only parameter that forms part of the
	// result and is never passed by a caller.
	functionArgumentModeOut

	// functionArgumentModeInOut is a parameter that is both passed in and returned.
	functionArgumentModeInOut

	// functionArgumentModeVariadic is a trailing parameter that accepts any number of
	// values.
	functionArgumentModeVariadic
)

// functionParameters holds a CREATE FUNCTION or CREATE PROCEDURE parameter list split
// into call arguments and result parameters.
type functionParameters struct {
	// procedureInputs contains only those slots that identify a procedure.
	procedureInputs []sqlmodel.FunctionArgument

	// inputs are the parameters a caller passes (IN, INOUT, VARIADIC, and procedure OUT).
	inputs []sqlmodel.FunctionArgument

	// outputs are the parameters that form the result (OUT and INOUT).
	outputs []sqlmodel.FunctionArgument
}

// add files a parameter among the parameters a caller passes, unless it is an OUT
// parameter of a function, and among those that form the result when it is an OUT or
// INOUT parameter.
//
// Takes argument (sqlmodel.FunctionArgument) which is the parameter.
// Takes mode (functionArgumentMode) which is its declared mode.
// Takes procedure (bool) which is true for a parameter of a procedure, whose caller
// passes its OUT parameters too.
func (parameters *functionParameters) add(argument sqlmodel.FunctionArgument, mode functionArgumentMode, procedure bool) {
	if procedure && mode != functionArgumentModeOut {
		parameters.procedureInputs = append(parameters.procedureInputs, argument)
	}
	if mode != functionArgumentModeOut || procedure {
		parameters.inputs = append(parameters.inputs, argument)
	}
	if mode == functionArgumentModeOut || mode == functionArgumentModeInOut {
		parameters.outputs = append(parameters.outputs, argument)
	}
}

// parseCreateType parses a CREATE TYPE or CREATE DOMAIN statement and dispatches by kind.
//
// Takes engine (*Dialect) which supplies type-resolution context.
//
// Returns *ast.SchemaChange which describes the type mutation, or nil when the body is
// not a recognised form.
// Returns error when the type name fails to parse.
func (p *parser) parseCreateType(engine *Dialect) (*ast.SchemaChange, error) {
	if err := p.requireKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	domain := p.MatchKeyword("DOMAIN")
	if !domain {
		if err := p.requireKeyword(keywordTYPE); err != nil {
			return nil, err
		}
	}
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	schema, typeName, err := p.parseSchemaQualifiedName()
	if err != nil {
		return nil, err
	}
	return p.parseCreateTypeBody(engine, domain, schema, typeName, ifNotExists)
}

// parseCreateTypeBody parses what follows the name in a CREATE TYPE or CREATE DOMAIN
// statement.
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes domain (bool) which is true for CREATE DOMAIN.
// Takes schema (string) which is the schema name of the new type.
// Takes typeName (string) which is the type's name.
// Takes ifNotExists (bool) which permits an existing target.
//
// Returns *ast.SchemaChange which describes the type mutation, or nil when the body is
// not a recognised form.
// Returns error when a composite type's field fails to parse.
func (p *parser) parseCreateTypeBody(engine *Dialect, domain bool, schema, typeName string, ifNotExists bool) (*ast.SchemaChange, error) {
	if domain {
		return p.parseCreateDomain(engine, schema, typeName, ifNotExists), nil
	}
	if !p.MatchKeyword(keywordAS) {
		if p.Current().Kind == tokenLeftParen {
			return nil, p.requireSkipParenthesised()
		}
		return nil, nil
	}
	if p.MatchKeyword("ENUM") {
		return p.parseCreateEnum(schema, typeName, ifNotExists)
	}
	if p.Current().Kind == tokenLeftParen {
		return p.parseCreateCompositeType(engine, schema, typeName, ifNotExists)
	}
	if err := p.requireKeyword("RANGE"); err != nil {
		return nil, err
	}
	if p.Current().Kind != tokenLeftParen {
		return nil, p.syntaxError("expected '(' to open the range type's options")
	}
	return p.parseCreateRange(engine, schema, typeName)
}

// parseCreateDomain reads the domain's base type and NOT NULL constraint.
//
// Takes engine (*Dialect) which normalises the base type.
// Takes schema (string) which is the schema name of the new domain.
// Takes name (string) which is the domain name.
// Takes ifNotExists (bool) which permits an existing target.
//
// Returns *ast.SchemaChange which describes the domain creation.
func (p *parser) parseCreateDomain(engine *Dialect, schema, name string, ifNotExists bool) *ast.SchemaChange {
	p.MatchKeyword(keywordAS)
	baseType, arrayDimensions := p.parseColumnType(engine)
	notNull := false
	for !p.AtEnd() && p.Current().Kind != tokenSemicolon && p.Current().Kind != tokenRightParen {
		switch {
		case p.Current().Kind == tokenLeftParen:
			if p.requireSkipParenthesised() != nil {
				return nil
			}
		case p.IsKeyword(keywordNOT) && p.Peek().IsKeyword(tokenIdentifier, keywordNULL):
			p.Advance()
			p.Advance()
			notNull = true
		default:
			p.Advance()
		}
	}
	return ast.NewSchemaChange(ast.NewDomain(sqlmodel.TableName{Schema: schema, Name: name}, baseType, arrayDimensions, notNull, ifNotExists))
}

// parseCreateEnum parses the value list of a CREATE TYPE ... AS ENUM.
//
// Takes schema (string) which is the schema name of the new enum.
// Takes typeName (string) which is the enum type name.
// Takes ifNotExists (bool) which permits an existing target.
//
// Returns *ast.SchemaChange which describes the enum creation.
// Returns error which is always nil.
func (p *parser) parseCreateEnum(schema, typeName string, ifNotExists bool) (*ast.SchemaChange, error) {
	values := p.parseEnumValues()
	return ast.NewSchemaChange(&ast.CreateEnum{
		Type:        sqlmodel.TableName{Schema: schema, Name: typeName},
		Values:      values,
		IfNotExists: ifNotExists,
	}), nil
}

// parseEnumValues collects string literals from a parenthesised enum list.
//
// Returns []string which holds the enum value labels in declaration order.
func (p *parser) parseEnumValues() []string {
	if p.Current().Kind != tokenLeftParen {
		return nil
	}
	p.Advance()

	var values []string
	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		if p.Current().Kind == tokenString {
			values = append(values, p.Current().Value)
		}
		p.Advance()
	}
	if p.Current().Kind == tokenRightParen {
		p.Advance()
	}
	return values
}

// parseCreateCompositeType parses a CREATE TYPE ... AS (field type, ...) body.
//
// A field past maxReturnsTableColumns fails the statement with a syntax error at it.
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes schema (string) which is the schema name of the new type.
// Takes typeName (string) which is the composite type name.
// Takes ifNotExists (bool) which permits an existing target.
//
// Returns *ast.SchemaChange which describes the type creation.
// Returns error when a field name fails to parse or the type declares too many fields.
func (p *parser) parseCreateCompositeType(
	engine *Dialect,
	schema, typeName string,
	ifNotExists bool,
) (*ast.SchemaChange, error) {
	p.Advance()

	var columns []sqlmodel.Column
	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		if len(columns) == maxReturnsTableColumns {
			return nil, p.syntaxError(fmt.Sprintf("a composite type holds at most %d fields", maxReturnsTableColumns))
		}
		fieldName, fieldError := p.parseIdentifierOrKeyword()
		if fieldError != nil {
			return nil, fieldError
		}
		fieldType, arrayDimensions := p.parseColumnType(engine)
		columns = append(columns, newNullableColumn(fieldName, fieldType, arrayDimensions))

		if p.Current().Kind == tokenComma {
			p.Advance()
		}
	}
	if p.Current().Kind == tokenRightParen {
		p.Advance()
	}

	return ast.NewSchemaChange(&ast.CreateCompositeType{
		Type:        sqlmodel.TableName{Schema: schema, Name: typeName},
		Fields:      columns,
		IfNotExists: ifNotExists,
	}), nil
}

// parseAlterType parses an ALTER TYPE or ALTER DOMAIN statement and dispatches by action.
// ADD VALUE, RENAME VALUE, RENAME TO and SET SCHEMA change the catalogue, and any other
// action leaves it as it is.
//
// Returns *ast.SchemaChange which describes the mutation, or nil when no recognised
// action follows.
// Returns error when the type name fails to parse.
func (p *parser) parseAlterType() (*ast.SchemaChange, error) {
	if err := p.requireKeyword("ALTER"); err != nil {
		return nil, err
	}
	if !p.MatchKeyword("DOMAIN") {
		if err := p.requireKeyword(keywordTYPE); err != nil {
			return nil, err
		}
	}

	schema, typeName, err := p.parseSchemaQualifiedName()
	if err != nil {
		return nil, err
	}

	switch {
	case p.IsKeyword("ADD") && p.Peek().IsKeyword(tokenIdentifier, "VALUE"):
		p.Advance()
		return p.parseAlterTypeAddValue(schema, typeName)
	case p.IsKeyword("RENAME") && (p.Peek().IsKeyword(tokenIdentifier, "ATTRIBUTE") ||
		p.Peek().IsKeyword(tokenIdentifier, keywordCONSTRAINT)):
		p.skipAlterActions(alterTypeActions...)
		return nil, nil
	case p.IsKeyword("RENAME") && p.Peek().IsKeyword(tokenIdentifier, "TO"):
		p.Advance()
		p.Advance()
		newName, nameError := p.parseIdentifierOrKeyword()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewSchemaChange(&ast.AlterTypeRename{Type: sqlmodel.TableName{Schema: schema, Name: typeName}, NewName: newName}), nil
	case p.MatchKeyword("RENAME"):
		return p.parseAlterTypeRenameValue(schema, typeName)
	case p.IsKeyword(keywordSET) && p.Peek().IsKeyword(tokenIdentifier, keywordSCHEMA):
		p.Advance()
		p.Advance()
		newSchema, schemaError := p.parseIdentifierOrKeyword()
		if schemaError != nil {
			return nil, schemaError
		}
		return ast.NewSchemaChange(&ast.AlterTypeSetSchema{Type: sqlmodel.TableName{Schema: schema, Name: typeName}, NewSchema: newSchema}), nil
	}

	p.skipAlterActions(alterTypeActions...)
	return nil, nil
}

// alterTypeActions lists the words that open the ALTER TYPE and ALTER DOMAIN actions the
// catalogue does not follow, such as OWNER TO, ADD ATTRIBUTE, SET DEFAULT and VALIDATE
// CONSTRAINT.
var alterTypeActions = []string{"OWNER", "ADD", keywordDROP, keywordALTER, "RENAME", keywordSET, "VALIDATE"}

// parseAlterTypeAddValue parses an ALTER TYPE ... ADD VALUE action, its IF NOT EXISTS and
// where its BEFORE or AFTER puts the value.
//
// Takes schema (string) which is the schema name of the target type.
// Takes typeName (string) which is the target enum type name.
//
// Returns *ast.SchemaChange which describes the mutation, or nil when the action is not
// recognisable.
// Returns error which is always nil.
func (p *parser) parseAlterTypeAddValue(schema, typeName string) (*ast.SchemaChange, error) {
	if !p.MatchKeyword("VALUE") {
		return nil, nil
	}

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	if p.Current().Kind != tokenString {
		return nil, nil
	}
	newValue := p.Advance().Value

	placement := ast.PlacementDefault
	switch {
	case p.MatchKeyword("BEFORE"):
		placement = ast.PlacementBefore
	case p.MatchKeyword("AFTER"):
		placement = ast.PlacementAfter
	}
	anchor := ""
	if placement != ast.PlacementDefault && p.Current().Kind == tokenString {
		anchor = p.Advance().Value
	}

	return ast.NewSchemaChange(&ast.AlterEnumAddValue{
		Type:        sqlmodel.TableName{Schema: schema, Name: typeName},
		Values:      []string{newValue},
		IfNotExists: ifNotExists,
		Placement: ast.Placement{
			Kind:   placement,
			Anchor: anchor,
		},
	}), nil
}

// parseAlterTypeRenameValue parses an enum RENAME VALUE action in ALTER TYPE. RENAME
// ATTRIBUTE actions leave the catalogue unchanged.
//
// Takes schema (string) which is the schema name of the target type.
// Takes typeName (string) which is the target enum type name.
//
// Returns *ast.SchemaChange which describes the mutation, or nil when the action is not
// recognisable.
// Returns error which is always nil.
func (p *parser) parseAlterTypeRenameValue(schema, typeName string) (*ast.SchemaChange, error) {
	if !p.MatchKeyword("VALUE") {
		return nil, nil
	}

	if p.Current().Kind != tokenString {
		return nil, nil
	}
	oldValue := p.Advance().Value

	if err := p.requireKeyword("TO"); err != nil {
		return nil, err
	}

	if p.Current().Kind != tokenString {
		return nil, nil
	}
	newValue := p.Advance().Value

	return ast.NewSchemaChange(&ast.AlterEnumRenameValue{
		Type: sqlmodel.TableName{Schema: schema, Name: typeName},
		From: oldValue,
		To:   newValue,
	}), nil
}

// parseDropType parses a DROP TYPE or DROP DOMAIN statement.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the type name fails to parse.
func (p *parser) parseDropType() (*ast.SchemaChange, error) {
	if err := p.requireKeyword(keywordDROP); err != nil {
		return nil, err
	}
	if !p.MatchKeyword("DOMAIN") {
		if err := p.requireKeyword(keywordTYPE); err != nil {
			return nil, err
		}
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	return p.parseDropTargets(func() (*ast.SchemaChange, error) {
		schema, typeName, nameError := p.parseSchemaQualifiedName()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewSchemaChange(&ast.DropType{
			Cascade:   false,
			Type:      sqlmodel.TableName{Schema: schema, Name: typeName},
			DropGuard: ast.DropGuard{IfExists: ifExists},
		}), nil
	}, true)
}

// parseCreateFunction parses a CREATE FUNCTION or CREATE PROCEDURE statement.
//
// Takes engine (*Dialect) which supplies type-resolution context.
//
// Returns *ast.SchemaChange which describes the function mutation.
// Returns error when a name, argument, or clause fails to parse.
func (p *parser) parseCreateFunction(engine *Dialect) (*ast.SchemaChange, error) {
	if err := p.requireKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	replaces := p.IsKeyword("OR")
	p.skipOrReplace()
	procedure := p.IsKeyword(keywordPROCEDURE)
	if err := p.requireKeyword("FUNCTION", keywordPROCEDURE); err != nil {
		return nil, err
	}

	schema, functionName, err := p.parseSchemaQualifiedName()
	if err != nil {
		return nil, err
	}

	parameters, parametersError := p.parseFunctionArgumentList(engine, procedure)
	if parametersError != nil {
		return nil, parametersError
	}

	definition := ast.NewFunctionReference(schema, functionName)
	definition.Arguments = parameters.inputs
	definition.IsVariadic = p.lastArgumentWasVariadic
	p.lastArgumentWasVariadic = false

	tableColumns := p.parseFunctionBody(engine, definition.Function)
	tableColumns = applyOutputParameters(definition.Function, parameters.outputs, tableColumns)
	if procedure && len(parameters.outputs) == 0 {
		definition.ReturnType = engine.NormaliseTypeName(voidTypeName)
	}
	definition.IsProcedure = procedure

	return ast.NewSchemaChange(&ast.CreateFunction{
		Name:            sqlmodel.TableName{Schema: schema, Name: functionName},
		Function:        definition,
		ProcedureInputs: parameters.procedureInputs,
		Columns:         tableColumns,
		Replaces:        replaces,
		IfNotExists:     false,
	}), nil
}

// parseFunctionArgumentList parses the parenthesised function argument list, splitting it
// into the parameters a caller passes and the parameters that form the result. A
// procedure's caller passes its OUT parameters too, as PostgreSQL's CALL takes them.
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes procedure (bool) which is true for the parameters of a procedure.
//
// Returns functionParameters which holds the input and output parameters.
// Returns error when an argument fails to parse.
func (p *parser) parseFunctionArgumentList(engine *Dialect, procedure bool) (functionParameters, error) {
	var parameters functionParameters
	if procedure {
		parameters.procedureInputs = []sqlmodel.FunctionArgument{}
	}
	if p.Current().Kind != tokenLeftParen {
		return parameters, nil
	}
	p.Advance()

	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		startPosition := p.Position
		argument, mode, argumentError := p.parseFunctionArgument(engine)
		if argumentError != nil {
			return functionParameters{}, argumentError
		}
		parameters.add(argument, mode, procedure)

		if p.Current().Kind == tokenComma {
			p.Advance()
		}

		if p.Position == startPosition {
			return functionParameters{}, dialectkit.NewParseError(p.Current(), "malformed function argument list: no progress")
		}
	}
	if p.Current().Kind == tokenRightParen {
		p.Advance()
	}

	return parameters, nil
}

// parseFunctionBody scans the trailing portion of a CREATE FUNCTION statement (RETURNS
// clause, LANGUAGE, volatility, AS body, etc.).
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes signature (*sqlmodel.Function) which is populated as clauses are recognised.
//
// Returns []sqlmodel.Column which holds the inline column definitions captured from a
// table-returning clause, or nil for scalar / SETOF composite return forms.
func (p *parser) parseFunctionBody(
	engine *Dialect,
	signature *sqlmodel.Function,
) []sqlmodel.Column {
	var tableColumns []sqlmodel.Column
	for !p.AtEnd() && p.Current().Kind != tokenSemicolon && p.Current().Kind != tokenEOF {
		columns, matched := p.parseFunctionBodyClause(engine, signature)
		if !matched {
			if !p.advanceRoutineBodyToken() {
				break
			}
			continue
		}
		if columns != nil {
			tableColumns = columns
		}
	}
	return tableColumns
}

// parseFunctionBodyClause parses one CREATE FUNCTION body clause.
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes signature (*sqlmodel.Function) which is populated when a clause is recognised.
//
// Returns []sqlmodel.Column which holds the RETURNS TABLE column definitions when the
// clause was a RETURNS TABLE, else nil.
// Returns bool which is true when a clause was consumed.
func (p *parser) parseFunctionBodyClause(
	engine *Dialect,
	signature *sqlmodel.Function,
) ([]sqlmodel.Column, bool) {
	if p.MatchKeyword("RETURNS") {
		columns := p.parseFunctionReturnsOrStrict(engine, signature)
		return columns, true
	}
	if p.MatchKeyword("LANGUAGE") {
		if !p.AtEnd() {
			signature.Language = strings.ToLower(p.Advance().Value)
		}
		return nil, true
	}
	if p.parseFunctionVolatilityAttribute(signature) {
		return nil, true
	}
	if p.parseFunctionNullInputAttribute(signature) {
		return nil, true
	}
	if p.Current().Kind == tokenDollarString || p.Current().Kind == tokenString || p.Current().Kind == tokenEscapeString {
		signature.BodySQL = p.Advance().Value
		return nil, true
	}
	if p.captureStandardFunctionBody(signature) {
		return nil, true
	}
	return nil, false
}

// captureStandardFunctionBody captures a SQL-standard function body, a RETURN expression
// or a BEGIN ATOMIC ...
//
// END block, as the function's body text exactly as written, so the catalogue sees what
// the body calls. Such a body is SQL, so a function that names no language is taken to be
// a SQL function.
//
// Takes signature (*sqlmodel.Function) which receives the body.
//
// Returns bool which is true when a body was captured.
func (p *parser) captureStandardFunctionBody(signature *sqlmodel.Function) bool {
	atomic := p.IsKeyword("BEGIN") && p.Peek().IsKeyword(tokenIdentifier, "ATOMIC")
	if !atomic && !p.IsKeyword("RETURN") {
		return false
	}
	start := p.Position
	for !p.AtEnd() && p.Current().Kind != tokenEOF && (atomic || p.Current().Kind != tokenSemicolon) {
		if !p.advanceRoutineBodyToken() {
			break
		}
	}
	signature.BodySQL = p.sourceText(start, p.Position)
	if signature.Language == "" {
		signature.Language = "sql"
	}
	return true
}

// advanceRoutineBodyToken passes a token or a balanced group in a routine's opaque SQL. A
// closing parenthesis outside a group belongs to no routine clause and remains at the
// statement boundary for its located syntax error.
//
// Returns bool which is false at a closing parenthesis or an unbalanced group.
func (p *parser) advanceRoutineBodyToken() bool {
	switch p.Current().Kind {
	case tokenRightParen:
		return false
	case tokenLeftParen:
		return p.requireSkipParenthesised() == nil
	default:
		p.Advance()
		return true
	}
}

// parseFunctionReturnsOrStrict parses RETURNS or RETURNS NULL ON NULL INPUT.
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes signature (*sqlmodel.Function) which receives the parsed return information.
//
// Returns []sqlmodel.Column which holds the RETURNS TABLE column definitions, or nil for
// the strict form and scalar / SETOF return forms.
func (p *parser) parseFunctionReturnsOrStrict(
	engine *Dialect,
	signature *sqlmodel.Function,
) []sqlmodel.Column {
	if p.MatchKeyword(keywordNULL) {
		p.MatchKeyword(keywordON)
		p.MatchKeyword(keywordNULL)
		p.MatchKeyword("INPUT")
		signature.IsStrict = true
		return nil
	}
	return p.parseFunctionReturns(engine, signature)
}

// parseFunctionVolatilityAttribute parses IMMUTABLE, STABLE, or VOLATILE.
//
// IMMUTABLE and STABLE functions cannot change the database, so they are read-only.
// VOLATILE says only that a call may give a different result each time. It says nothing
// about writing, so it leaves the data access to the body, which the catalogue scans.
//
// Takes signature (*sqlmodel.Function) which receives the data access classification.
//
// Returns bool which is true when an attribute was consumed.
func (p *parser) parseFunctionVolatilityAttribute(signature *sqlmodel.Function) bool {
	if p.MatchKeyword("IMMUTABLE") || p.MatchKeyword("STABLE") {
		signature.DataAccess = sqlmodel.DataAccessReadOnly
		return true
	}
	return p.MatchKeyword("VOLATILE")
}

// parseFunctionNullInputAttribute parses STRICT or CALLED ON NULL INPUT.
//
// Takes signature (*sqlmodel.Function) which receives the strict classification.
//
// Returns bool which is true when an attribute was consumed.
func (p *parser) parseFunctionNullInputAttribute(signature *sqlmodel.Function) bool {
	if p.MatchKeyword("STRICT") {
		signature.IsStrict = true
		return true
	}
	if p.MatchKeyword("CALLED") {
		p.MatchKeyword(keywordON)
		p.MatchKeyword(keywordNULL)
		p.MatchKeyword("INPUT")
		return true
	}
	return false
}

// parseFunctionReturns parses the RETURNS clause of a CREATE FUNCTION statement.
//
// For RETURNS TABLE (col1 type1, ...) it captures the inline column definitions and
// returns them. For RETURNS SETOF type or RETURNS type it records the type on the
// signature and returns nil.
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes signature (*sqlmodel.Function) which receives the return type and SETOF flag.
//
// Returns []sqlmodel.Column which holds the RETURNS TABLE column definitions, or nil for
// scalar and SETOF return forms.
func (p *parser) parseFunctionReturns(
	engine *Dialect,
	signature *sqlmodel.Function,
) []sqlmodel.Column {
	if p.MatchKeyword(keywordTABLE) {
		signature.ReturnsSet = true
		if p.Current().Kind == tokenLeftParen {
			return p.parseFunctionReturnsTableColumns(engine)
		}
		return nil
	}
	if p.MatchKeyword("SETOF") {
		signature.ReturnsSet = true
	}
	returnType, _ := p.parseColumnType(engine)
	signature.ReturnType = returnType
	return nil
}

// parseFunctionReturnsTableColumns parses the column list inside a RETURNS TABLE (col
// type, col type, ...) clause.
//
// A column whose name is malformed, or one past maxReturnsTableColumns, records a syntax
// error at it, which fails the statement, and ends the list.
//
// Takes engine (*Dialect) which supplies type-resolution context.
//
// Returns []sqlmodel.Column which holds the parsed RETURNS TABLE columns, or nil when the
// list is malformed.
func (p *parser) parseFunctionReturnsTableColumns(engine *Dialect) []sqlmodel.Column {
	if p.Current().Kind != tokenLeftParen {
		return nil
	}
	p.Advance()

	columns := make([]sqlmodel.Column, 0)
	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		if len(columns) == maxReturnsTableColumns {
			_ = p.syntaxError(fmt.Sprintf("a function returns a table of at most %d columns", maxReturnsTableColumns))
			return nil
		}
		fieldName, fieldError := p.parseIdentifierOrKeyword()
		if fieldError != nil {
			_ = p.recordSyntaxError(fieldError)
			return nil
		}
		fieldType, arrayDimensions := p.parseColumnType(engine)
		columns = append(columns, newNullableColumn(fieldName, fieldType, arrayDimensions))

		if p.Current().Kind == tokenComma {
			p.Advance()
		}
	}
	if p.Current().Kind == tokenRightParen {
		p.Advance()
	}
	return columns
}

// parseFunctionArgument parses one CREATE FUNCTION argument.
//
// It accepts an optional mode, name, and default. A multiword type at the end of the
// argument is an unnamed type, rather than a name followed by a type.
//
// Takes engine (*Dialect) which supplies type-resolution context.
//
// Returns sqlmodel.FunctionArgument which is the parsed argument.
// Returns functionArgumentMode which is the declared parameter mode.
// Returns error when the argument has no type.
func (p *parser) parseFunctionArgument(engine *Dialect) (sqlmodel.FunctionArgument, functionArgumentMode, error) {
	mode := p.parseFunctionArgumentMode()

	savedPosition := p.Position
	if unnamedType, arrayDimensions := p.parseColumnType(engine); p.Position > savedPosition+1 && p.endsFunctionArgument() {
		argument := sqlmodel.FunctionArgument{
			Name:       "",
			Type:       arrayTypeOf(unnamedType, arrayDimensions),
			IsOptional: false,
			NotNull:    false,
		}
		argument.IsOptional = p.skipArgumentDefaultIfPresent()
		return argument, mode, nil
	}
	p.Position = savedPosition
	possibleName, _ := p.parseIdentifierOrKeyword()

	if p.Current().Kind == tokenIdentifier && !p.isPostgresColumnConstraintKeyword() &&
		!p.IsKeyword(keywordDEFAULT, "COMMA") &&
		p.Current().Kind != tokenComma && p.Current().Kind != tokenRightParen {
		argumentType, arrayDimensions := p.parseColumnType(engine)
		argument := sqlmodel.FunctionArgument{
			Name:       possibleName,
			Type:       arrayTypeOf(argumentType, arrayDimensions),
			IsOptional: false,
			NotNull:    false,
		}
		argument.IsOptional = p.skipArgumentDefaultIfPresent()
		return argument, mode, nil
	}

	p.Position = savedPosition
	argumentType, arrayDimensions := p.parseColumnType(engine)
	if p.Position == savedPosition {
		return sqlmodel.FunctionArgument{}, mode, dialectkit.NewParseError(p.Current(), "expected the argument's type")
	}
	argument := sqlmodel.FunctionArgument{
		Type:       arrayTypeOf(argumentType, arrayDimensions),
		Name:       "",
		IsOptional: false,
		NotNull:    false,
	}
	argument.IsOptional = p.skipArgumentDefaultIfPresent()
	return argument, mode, nil
}

// endsFunctionArgument reports whether the cursor is at the end of a function argument's
// type. The type ends at a comma or closing parenthesis, or at the DEFAULT or equals sign
// of a default.
//
// Returns bool which is true at such a token.
func (p *parser) endsFunctionArgument() bool {
	current := p.Current()
	return current.Kind == tokenComma || current.Kind == tokenRightParen || p.IsKeyword(keywordDEFAULT) ||
		current.Kind == tokenOperator && current.Value == "="
}

// skipArgumentDefaultIfPresent consumes the default of a function argument, written after
// DEFAULT or an equals sign, as PostgreSQL accepts both.
//
// Returns bool which is true when the argument has a default, so a call may leave it out.
func (p *parser) skipArgumentDefaultIfPresent() bool {
	switch {
	case p.MatchKeyword(keywordDEFAULT):
	case p.Current().Kind == tokenOperator && p.Current().Value == "=":
		p.Advance()
	default:
		return false
	}
	p.SkipArgumentDefault(tokenLeftParen, tokenRightParen, tokenComma)
	return true
}

// parseFunctionArgumentMode consumes an optional IN, OUT, INOUT, or VARIADIC mode
// keyword, recording a VARIADIC parameter on the parser so the signature can be marked
// variadic.
//
// Returns functionArgumentMode which is the declared mode, functionArgumentModeIn when
// none is written.
func (p *parser) parseFunctionArgumentMode() functionArgumentMode {
	switch {
	case p.MatchKeyword("IN"):
		return functionArgumentModeIn
	case p.MatchKeyword("OUT"):
		return functionArgumentModeOut
	case p.MatchKeyword("INOUT"):
		return functionArgumentModeInOut
	case p.MatchKeyword("VARIADIC"):
		p.lastArgumentWasVariadic = true
		return functionArgumentModeVariadic
	}
	return functionArgumentModeIn
}

// parseDropFunction parses a DROP FUNCTION or DROP PROCEDURE statement.
//
// Takes engine (*Dialect) which selects the database dialect.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the function name fails to parse.
func (p *parser) parseDropFunction(engine *Dialect) (*ast.SchemaChange, error) {
	if err := p.requireKeyword(keywordDROP); err != nil {
		return nil, err
	}
	routine := ast.RoutineFunction
	if p.IsKeyword(keywordPROCEDURE) {
		routine = ast.RoutineProcedure
	}
	if err := p.requireKeyword("FUNCTION", keywordPROCEDURE); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	return p.parseDropTargets(func() (*ast.SchemaChange, error) {
		schema, functionName, nameError := p.parseSchemaQualifiedName()
		if nameError != nil {
			return nil, nameError
		}
		drop := &ast.DropFunction{
			Name:             sqlmodel.TableName{Schema: schema, Name: functionName},
			DropGuard:        ast.DropGuard{IfExists: ifExists},
			Routine:          routine,
			FirstSchema:      false,
			AllowOutputTypes: false,
			Arguments:        nil,
		}
		if err := p.readDropSignature(engine, drop); err != nil {
			return nil, err
		}
		return ast.NewSchemaChange(drop), nil
	}, false)
}

// readDropSignature records routine input types in signature order.
//
// Empty parentheses select the zero-input overload. Omitting the signature selects by
// name.
//
// Takes engine (*Dialect) which selects the database dialect.
// Takes drop (*ast.DropFunction) which receives the routine's argument types.
//
// Returns error when a routine argument cannot be parsed.
func (p *parser) readDropSignature(engine *Dialect, drop *ast.DropFunction) error {
	if p.Current().Kind != tokenLeftParen {
		return nil
	}
	p.Advance()
	drop.Arguments = []sqlmodel.FunctionArgument{}
	drop.AllowOutputTypes = drop.Routine == ast.RoutineProcedure
	defer func() { p.lastArgumentWasVariadic = false }()
	for p.Current().Kind != tokenRightParen {
		if p.IsKeyword("IN", "OUT", "INOUT", "VARIADIC") {
			drop.AllowOutputTypes = false
		}
		argument, mode, err := p.parseFunctionArgument(engine)
		if err != nil {
			return err
		}
		if argument.IsOptional {
			return p.syntaxError("a DROP routine signature cannot specify a default")
		}
		if mode != functionArgumentModeOut {
			drop.Arguments = append(drop.Arguments, argument)
		}
		if p.Current().Kind != tokenComma {
			break
		}
		p.Advance()
		if p.Current().Kind == tokenRightParen {
			return p.syntaxError("expected an argument type after comma")
		}
	}
	if p.Current().Kind != tokenRightParen {
		return p.syntaxError("unmatched parenthesis")
	}
	p.Advance()
	return nil
}

// parseCreateSchema parses a CREATE SCHEMA statement.
//
// Returns *ast.SchemaChange which describes the schema creation.
// Returns error when the schema or role name fails to parse.
func (p *parser) parseCreateSchema() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordCREATE, keywordSCHEMA); err != nil {
		return nil, err
	}

	if _, err := p.MatchIfNotExists(); err != nil {
		return nil, err
	}

	if p.MatchKeyword("AUTHORIZATION") {
		roleName, roleError := p.parseIdentifierOrKeyword()
		if roleError != nil {
			return nil, roleError
		}
		return ast.NewSchemaChange(&ast.CreateSchema{Name: roleName, Cluster: "", Engine: "", Comment: ""}), nil
	}

	schemaName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	if p.MatchKeyword("AUTHORIZATION") {
		if _, err := p.requireIdentifierOrKeyword(); err != nil {
			return nil, err
		}
	}

	return ast.NewSchemaChange(&ast.CreateSchema{Name: schemaName, Cluster: "", Engine: "", Comment: ""}), nil
}

// parseDropSchema parses a DROP SCHEMA statement.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the schema name fails to parse.
func (p *parser) parseDropSchema() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordDROP, keywordSCHEMA); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	return p.parseDropTargets(func() (*ast.SchemaChange, error) {
		schemaName, nameError := p.parseIdentifierOrKeyword()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewSchemaChange(&ast.DropSchema{Name: schemaName, DropGuard: ast.DropGuard{IfExists: ifExists}, Cluster: ""}), nil
	}, false)
}

// parseCreateExtension parses a CREATE EXTENSION statement.
//
// Returns *ast.SchemaChange which describes the extension creation.
// Returns error when the extension name fails to parse.
func (p *parser) parseCreateExtension() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordCREATE, "EXTENSION"); err != nil {
		return nil, err
	}

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	extensionName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}

	schemaName := ""
	p.MatchKeyword(keywordWITH)
	for {
		switch {
		case p.MatchKeyword(keywordSCHEMA):
			name, nameError := p.requireIdentifierOrKeyword()
			if nameError != nil {
				return nil, nameError
			}
			schemaName = name
		case p.MatchKeyword("VERSION"), p.MatchKeyword(keywordFROM):
			if _, versionError := p.requireIdentifierOrKeyword(); versionError != nil {
				return nil, versionError
			}
		case p.MatchKeyword(keywordCASCADE):
		default:
			return ast.NewSchemaChange(&ast.CreateExtension{Name: extensionName, InstallSchema: schemaName, IfNotExists: ifNotExists}), nil
		}
	}
}

// parseDropExtension parses a DROP EXTENSION statement of one or more extensions, with IF
// EXISTS and CASCADE or RESTRICT.
//
// Returns *ast.SchemaChange which unloads the first extension, carrying the rest as
// additional mutations.
// Returns error when the statement does not name an extension.
func (p *parser) parseDropExtension() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordDROP, "EXTENSION"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	return p.parseDropTargets(func() (*ast.SchemaChange, error) {
		name, nameError := p.requireIdentifierOrKeyword()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewSchemaChange(&ast.DropExtension{Name: name, IfExists: ifExists, Cascade: false}), nil
	}, true)
}

// arrayTypeOf wraps a scalar type in an array type once per array dimension, such as the
// text[] or text[][] of a CREATE FUNCTION argument or a function's array result.
//
// Function arguments carry their array-ness in the SQLType itself, unlike table columns
// which record it on Column.IsArray/ArrayDimensions, so the overload resolver can tell a
// call to f(text) from a call to f(text[]). The element type is preserved verbatim, so a
// schema-qualified or modified base type keeps its identity. A zero dimension count
// returns the element type unchanged.
//
// Takes elementType (sqlmodel.SQLType) which is the scalar (non-array) type.
// Takes dimensions (int) which is the number of array dimensions to wrap.
//
// Returns sqlmodel.SQLType which is elementType wrapped in that many array layers.
func arrayTypeOf(elementType sqlmodel.SQLType, dimensions int) sqlmodel.SQLType {
	wrapped := elementType
	for range dimensions {
		element := wrapped
		wrapped = sqlmodel.SQLType{}
		wrapped.Category = sqlmodel.TypeCategoryArray
		wrapped.EngineName = element.EngineName + arraySubscriptSuffix
		wrapped.ElementType = &element
	}
	return wrapped
}

// applyOutputParameters folds a function's OUT and INOUT parameters into its result shape
// when the RETURNS clause leaves it open (absent, record, or SETOF record).
//
// One output parameter becomes the return type, and names the column a call in a FROM
// clause gives. Several become the result columns, and the return type is cleared so the
// catalogue synthesises a row type from them, exactly as for RETURNS TABLE.
//
// Takes signature (*sqlmodel.Function) which receives the return type.
// Takes outputs ([]sqlmodel.FunctionArgument) which are the OUT and INOUT parameters.
// Takes tableColumns ([]sqlmodel.Column) which are any RETURNS TABLE columns.
//
// Returns []sqlmodel.Column which is the result column list to record.
func applyOutputParameters(
	signature *sqlmodel.Function,
	outputs []sqlmodel.FunctionArgument,
	tableColumns []sqlmodel.Column,
) []sqlmodel.Column {
	if len(outputs) == 0 || tableColumns != nil || !isOpenReturnType(signature.ReturnType) {
		return tableColumns
	}
	if len(outputs) == 1 {
		signature.ReturnType = outputs[0].Type
		signature.ResultName = outputs[0].Name
		return nil
	}
	columns := make([]sqlmodel.Column, 0, len(outputs))
	for index := range outputs {
		columns = append(columns, sqlmodel.NewColumn(outputs[index].Name, outputs[index].Type, true))
	}
	signature.ReturnType = sqlmodel.SQLType{}
	return columns
}

// isOpenReturnType reports whether a parsed return type leaves the result shape to the
// function's output parameters by omitting the RETURNS clause or using the generic record
// type.
//
// Takes returnType (sqlmodel.SQLType) which is the parsed return type.
//
// Returns bool which is true when output parameters define the result.
func isOpenReturnType(returnType sqlmodel.SQLType) bool {
	return returnType.EngineName == "" || strings.EqualFold(returnType.EngineName, "record")
}
