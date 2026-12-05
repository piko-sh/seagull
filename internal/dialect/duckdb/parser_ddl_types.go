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
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// macroEngine is what parsing a macro needs from the dialect. It resolves argument type
// names and gives the built-in functions a macro body calls, whose data access the macro
// takes on.
type macroEngine interface {
	typeNormaliser

	// BuiltinFunctions returns the dialect's built-in function catalogue.
	//
	// Returns *ast.FunctionCatalogue which holds the built-in functions.
	BuiltinFunctions() *ast.FunctionCatalogue
}

// parseCreateType parses a DuckDB enum or a domain over another type.
//
// DuckDB rejects PostgreSQL-style composite definitions. OR REPLACE drops the previous
// definition first.
//
// Takes engine (typeNormaliser) which normalises the named type.
//
// Returns *ast.SchemaChange which describes the catalogue change.
// Returns error when the statement is malformed.
func (p *parser) parseCreateType(engine typeNormaliser) (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	replaceExisting := p.skipOrReplace()
	if _, err := p.ExpectKeyword(keywordTYPE); err != nil {
		return nil, err
	}
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	schema, typeName, err := p.parseSchemaQualifiedName()
	if err != nil {
		return nil, err
	}
	if _, err := p.ExpectKeyword(keywordAS); err != nil {
		return nil, err
	}

	create, err := p.parseCreateTypeBody(engine, schema, typeName, ifNotExists)
	if err != nil {
		return nil, err
	}
	if !replaceExisting {
		return create, nil
	}
	drop := ast.NewSchemaChange(&ast.DropType{
		Cascade:   false,
		Type:      sqlmodel.TableName{Schema: schema, Name: typeName},
		DropGuard: ast.DropGuard{IfExists: true},
	})
	drop.AdditionalMutations = []*ast.SchemaChange{create}
	return drop, nil
}

// parseCreateTypeBody parses what follows AS in a CREATE TYPE statement.
//
// Takes engine (typeNormaliser) which normalises the named type.
// Takes schema (string) which is the schema for the new type.
// Takes typeName (string) which is the name of the new type.
// Takes ifNotExists (bool) which permits an existing target.
//
// Returns *ast.SchemaChange which creates the enum or the domain.
// Returns error when the body is malformed.
func (p *parser) parseCreateTypeBody(engine typeNormaliser, schema, typeName string, ifNotExists bool) (*ast.SchemaChange, error) {
	if p.MatchKeyword("ENUM") {
		return p.parseCreateEnum(schema, typeName, ifNotExists)
	}
	if p.Current().Kind == tokenLeftParen {
		return nil, p.syntaxErrorAt("DuckDB has no composite type written AS (...); write AS STRUCT(...)")
	}
	if p.AtEnd() {
		return nil, p.syntaxErrorAt("expected the type the new type names")
	}
	baseType, arrayDimensions := p.parseColumnType(engine)
	if err := p.syntaxError(); err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(ast.NewDomain(sqlmodel.TableName{Schema: schema, Name: typeName}, baseType, arrayDimensions, false, ifNotExists)), nil
}

// parseCreateEnum parses the body of a CREATE TYPE ... AS ENUM statement.
//
// Takes schema (string) which is the schema for the new enum.
// Takes typeName (string) which is the name of the new enum.
// Takes ifNotExists (bool) which permits an existing target.
//
// Returns *ast.SchemaChange which describes the create-enum mutation.
// Returns error which is always nil.
func (p *parser) parseCreateEnum(schema, typeName string, ifNotExists bool) (*ast.SchemaChange, error) {
	values := p.parseEnumValues()
	return ast.NewSchemaChange(&ast.CreateEnum{
		Type:        sqlmodel.TableName{Schema: schema, Name: typeName},
		Values:      values,
		IfNotExists: ifNotExists,
	}), nil
}

// parseEnumValues parses a parenthesised list of enum string literals.
//
// Returns []string which lists the parsed enum values in declared order.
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

// parseAlterType refuses an ALTER TYPE statement, which DuckDB does not have. DuckDB adds
// no value to an enum, renames none and moves no type.
//
// Returns *ast.SchemaChange which is always nil.
// Returns error which is the syntax error at TYPE.
func (p *parser) parseAlterType() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("ALTER"); err != nil {
		return nil, err
	}
	return nil, p.syntaxErrorAt("DuckDB has no ALTER TYPE")
}

// parseDropType parses a DROP TYPE statement.
//
// Returns *ast.SchemaChange which describes the drop-type mutation.
// Returns error when parsing the type name fails.
func (p *parser) parseDropType() (*ast.SchemaChange, error) {
	if err := p.expectKeywords(keywordDROP, keywordTYPE); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	schema, typeName, err := p.parseSchemaQualifiedName()
	if err != nil {
		return nil, err
	}

	p.MatchKeyword(keywordCASCADE)
	p.MatchKeyword(keywordRESTRICT)

	return ast.NewSchemaChange(&ast.DropType{
		Cascade:   false,
		Type:      sqlmodel.TableName{Schema: schema, Name: typeName},
		DropGuard: ast.DropGuard{IfExists: ifExists},
	}), nil
}

// parseCreateMacro parses a CREATE [OR REPLACE] [TEMP] MACRO or FUNCTION statement.
//
// A scalar macro's body is parsed as an expression, from which its return type is
// inferred where it can be, and its data access is taken from the functions the body
// calls. A table macro's body is recorded as SQL, so its data access is taken from the
// query and its columns can be typed against the catalogue.
//
// Takes engine (macroEngine) which normalises argument type names and holds the built-in
// functions.
//
// Returns *ast.SchemaChange which describes the create-function mutation.
// Returns error when parsing the name, arguments or body fails.
func (p *parser) parseCreateMacro(engine macroEngine) (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	replaces := p.skipOrReplace()
	p.skipTemporary()
	if _, err := p.ExpectKeyword(keywordMACRO, "FUNCTION"); err != nil {
		return nil, err
	}
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	schema, macroName, err := p.parseSchemaQualifiedName()
	if err != nil {
		return nil, err
	}

	arguments, argumentsError := p.parseFunctionArgumentList(engine)
	if argumentsError != nil {
		return nil, argumentsError
	}

	definition := ast.NewFunctionReference(schema, macroName)
	definition.Arguments = arguments
	definition.IsVariadic = p.lastArgumentWasVariadic
	p.lastArgumentWasVariadic = false

	if _, err := p.ExpectKeyword(keywordAS); err != nil {
		p.recordSyntaxError(err)
		return nil, err
	}

	var tableColumns []sqlmodel.Column
	var unanalysed *ast.Warning
	if p.MatchKeyword(keywordTABLE) {
		definition.ReturnsSet = true
		definition.Language = "sql"
		definition.BodySQL = p.sourceText(p.Position, len(p.Tokens))
		var bodyError error
		if tableColumns, unanalysed, bodyError = p.captureTableMacroColumns(); bodyError != nil {
			return nil, bodyError
		}
	} else if err := p.captureMacroBody(definition, engine.BuiltinFunctions()); err != nil {
		return nil, err
	}

	return changeWithUnanalysedBody(ast.NewSchemaChange(&ast.CreateFunction{
		Name:            sqlmodel.TableName{Schema: schema, Name: macroName},
		Function:        definition,
		Columns:         tableColumns,
		Replaces:        replaces,
		IfNotExists:     ifNotExists,
		ProcedureInputs: nil,
	}), unanalysed), nil
}

// captureTableMacroColumns analyses the query body of a CREATE MACRO ... AS TABLE macro
// so its projected columns are stored on the catalogue mutation.
//
// attachReturnsTableColumns then builds a synthetic composite return type from them, so a
// query that uses the macro in a FROM clause resolves its output columns instead of being
// reported as an unknown table-valued function. TableValuedFunctionFromCatalogue types
// them against the catalogue. When Seagull cannot analyse the body, as analyseQueryBody
// describes, the macro stays registered as a set-returning function with no columns, and
// the warning returned says why. A malformed body fails the statement.
//
// Returns []sqlmodel.Column which holds the macro's projected columns by name, or nil
// when the body is not analysed.
// Returns *ast.Warning which says why the body was not analysed, or nil.
// Returns error when the body is missing or malformed.
func (p *parser) captureTableMacroColumns() ([]sqlmodel.Column, *ast.Warning, error) {
	analysis, unanalysed, err := p.analyseQueryBody("the table macro's query")
	if analysis == nil {
		return nil, unanalysed, err
	}
	var columns []sqlmodel.Column
	for index := range analysis.OutputColumns {
		name := analysis.OutputColumns[index].Name
		if name == "" {
			name = analysis.OutputColumns[index].ColumnName
		}
		if name == "" {
			continue
		}
		columns = append(columns, sqlmodel.NewColumn(name, sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), true))
	}
	return columns, nil, nil
}

// captureMacroBody records a scalar macro's expression and infers its type and data
// access.
//
// Types that depend on parameters are resolved later, using the arguments supplied at
// each call.
//
// Takes definition (*ast.FunctionDefinition) which receives the inferred return type and
// the data access.
// Takes builtins (*ast.FunctionCatalogue) which holds the built-in functions.
//
// Returns error when the body is malformed or leaves tokens unparsed.
func (p *parser) captureMacroBody(definition *ast.FunctionDefinition, builtins *ast.FunctionCatalogue) error {
	if p.AtEnd() {
		return p.syntaxErrorAt("expected the macro body")
	}
	bodyStart := p.Position
	expression := p.parseExpression()
	if err := p.requireEnd(); err != nil {
		return err
	}
	if syntaxErr := p.syntaxError(); syntaxErr != nil {
		return syntaxErr
	}
	definition.BodySQL = p.sourceText(bodyStart, p.Position)

	if expression != nil {
		definition.ReturnType = p.inferMacroReturnType(expression)
	}
	definition.DataAccess = macroDataAccess(expression, builtins)
	return nil
}

// inferMacroReturnType infers the return type of a macro body from its top-level
// expression.
//
// Takes expression (ast.Expression) which is the parsed body expression to inspect.
//
// Returns sqlmodel.SQLType which is the inferred return type, defaulting to the unknown
// category when inference is unavailable.
func (p *parser) inferMacroReturnType(expression ast.Expression) sqlmodel.SQLType {
	switch typed := expression.(type) {
	case *ast.LiteralExpression:
		return inferLiteralType(typed.TypeName)
	case *ast.BinaryOpExpression:
		if typed.Operator == "||" {
			return sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar")
		}
		return p.inferMacroReturnType(typed.Left)
	case *ast.CastExpression:
		normalised := p.types.normalise(typed.TypeName)
		return normalised
	default:
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
	}
}

// parseFunctionArgumentList parses a parenthesised list of function or macro argument
// declarations.
//
// Takes engine (typeNormaliser) which normalises argument type names.
//
// Returns []sqlmodel.FunctionArgument which lists the parsed arguments in declared order,
// or nil when no argument list is present.
// Returns error when any individual argument fails to parse.
func (p *parser) parseFunctionArgumentList(engine typeNormaliser) ([]sqlmodel.FunctionArgument, error) {
	if p.Current().Kind != tokenLeftParen {
		return nil, nil
	}
	p.Advance()

	var arguments []sqlmodel.FunctionArgument
	for !p.AtEnd() && p.Current().Kind != tokenRightParen {
		positionBefore := p.Position
		argument, argumentError := p.parseFunctionArgument(engine)
		if argumentError != nil {
			return nil, argumentError
		}
		arguments = append(arguments, argument)

		if p.Current().Kind == tokenComma {
			p.Advance()
		}

		if p.Position == positionBefore {
			return nil, p.syntaxErrorAt("malformed function argument list")
		}
	}
	if p.Current().Kind == tokenRightParen {
		p.Advance()
	}

	return arguments, nil
}

// parseFunctionArgument parses a single function or macro argument declaration, including
// optional mode keywords and default value.
//
// A macro parameter written `name := default` is optional and, like every untyped macro
// parameter, is recorded by its name in place of a type. DEFAULT marks a typed argument
// optional.
//
// Takes engine (typeNormaliser) which normalises the argument's type name.
//
// Returns sqlmodel.FunctionArgument which describes the parsed argument.
// Returns error which is always nil.
func (p *parser) parseFunctionArgument(engine typeNormaliser) (sqlmodel.FunctionArgument, error) {
	p.MatchKeyword("IN")
	p.MatchKeyword("OUT")
	p.MatchKeyword("INOUT")
	if p.MatchKeyword("VARIADIC") {
		p.lastArgumentWasVariadic = true
	}

	savedPosition := p.Position
	possibleName, _ := p.parseIdentifierOrKeyword()

	if possibleName != "" && p.matchMacroDefaultAssignment() {
		argument := sqlmodel.FunctionArgument{
			Name:       possibleName,
			Type:       untypedArgumentType(),
			IsOptional: true,
			NotNull:    false,
		}
		p.SkipArgumentDefault(tokenLeftParen, tokenRightParen, tokenComma)
		return argument, nil
	}

	if possibleName != "" && (p.Current().Kind == tokenComma || p.Current().Kind == tokenRightParen) {
		return sqlmodel.FunctionArgument{
			Name:       possibleName,
			Type:       untypedArgumentType(),
			IsOptional: false,
			NotNull:    false,
		}, nil
	}

	if p.Current().Kind == tokenIdentifier && !p.isDuckDBColumnConstraintKeyword() &&
		!p.IsKeyword(keywordDEFAULT, "COMMA") &&
		p.Current().Kind != tokenComma && p.Current().Kind != tokenRightParen {
		return p.parseTypedFunctionArgument(possibleName, engine), nil
	}

	p.Position = savedPosition
	return p.parseTypedFunctionArgument("", engine), nil
}

// parseTypedFunctionArgument parses a function argument's type and an optional DEFAULT,
// which makes the argument optional.
//
// Takes name (string) which is the argument's name, or empty when it has none.
// Takes engine (typeNormaliser) which normalises the argument's type name.
//
// Returns sqlmodel.FunctionArgument which describes the argument.
func (p *parser) parseTypedFunctionArgument(name string, engine typeNormaliser) sqlmodel.FunctionArgument {
	argumentType, arrayDimensions := p.parseColumnType(engine)
	argument := sqlmodel.FunctionArgument{
		Name:       name,
		Type:       functionArgumentArrayType(argumentType, arrayDimensions),
		IsOptional: false,
		NotNull:    false,
	}

	if p.MatchKeyword(keywordDEFAULT) {
		argument.IsOptional = true
		p.SkipArgumentDefault(tokenLeftParen, tokenRightParen, tokenComma)
	}
	return argument
}

// matchMacroDefaultAssignment consumes the `:=` that introduces a macro parameter's
// default value, which the tokeniser emits as a ":" operator followed by an "=" operator.
//
// Returns bool which is true when `:=` was consumed.
func (p *parser) matchMacroDefaultAssignment() bool {
	if p.Current().Kind != tokenOperator || p.Current().Value != ":=" {
		return false
	}
	p.Advance()
	return true
}

// parseDropFunction parses a DROP FUNCTION, DROP PROCEDURE, DROP MACRO or DROP MACRO
// TABLE statement.
//
// Returns *ast.SchemaChange which describes the drop-function mutation.
// Returns error when the keywords, qualified name, or argument list are malformed.
func (p *parser) parseDropFunction() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordDROP); err != nil {
		return nil, err
	}
	if p.MatchKeyword(keywordMACRO) {
		p.MatchKeyword(keywordTABLE)
	} else if _, err := p.ExpectKeyword("FUNCTION", "PROCEDURE"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	schema, functionName, err := p.parseSchemaQualifiedName()
	if err != nil {
		return nil, err
	}

	if err := p.skipParenthesisedIfPresent(); err != nil {
		return nil, err
	}

	p.MatchKeyword(keywordCASCADE)
	p.MatchKeyword(keywordRESTRICT)

	return ast.NewSchemaChange(&ast.DropFunction{
		Name:             sqlmodel.TableName{Schema: schema, Name: functionName},
		DropGuard:        ast.DropGuard{IfExists: ifExists},
		Routine:          ast.RoutineByName,
		FirstSchema:      false,
		AllowOutputTypes: false,
		Arguments:        nil,
	}), nil
}

// macroDataAccess works out a scalar macro's data access from the functions its body
// calls.
//
// It modifies data when a built-in it calls does, such as nextval. It is unknown when it
// calls a function that is not built in, such as another macro. It is read only
// otherwise.
//
// Takes body (ast.Expression) which is the macro's body.
// Takes builtins (*ast.FunctionCatalogue) which holds the built-in functions.
//
// Returns sqlmodel.FunctionDataAccess which is the macro's data access.
func macroDataAccess(body ast.Expression, builtins *ast.FunctionCatalogue) sqlmodel.FunctionDataAccess {
	access := sqlmodel.DataAccessReadOnly
	for _, name := range calledFunctionNames(body) {
		overloads, builtin := builtins.Functions[name]
		if !builtin {
			if _, polymorphic := polymorphicResolvers[name]; polymorphic {
				continue
			}
			access = sqlmodel.DataAccessUnknown
			continue
		}
		for _, overload := range overloads {
			if overload.DataAccess == sqlmodel.DataAccessModifiesData {
				return sqlmodel.DataAccessModifiesData
			}
		}
	}
	return access
}

// calledFunctionNames lists the lower-cased names of the functions an expression calls,
// window functions and the calls inside lambda bodies included.
//
// Takes expression (ast.Expression) which is the expression to search.
//
// Returns []string which holds the names in the order met.
func calledFunctionNames(expression ast.Expression) []string {
	var names []string
	for node := range ast.Preorder(expression) {
		if call, isCall := node.(*ast.FunctionCallExpression); isCall && call != nil {
			names = append(names, strings.ToLower(call.FunctionName))
		}
	}
	return names
}

// inferLiteralType maps a literal type-name keyword to a structured SQL type.
//
// Takes typeName (string) which is the literal's syntactic type name.
//
// Returns sqlmodel.SQLType which is the structured form of typeName, defaulting to the
// unknown category for unrecognised names.
func inferLiteralType(typeName string) sqlmodel.SQLType {
	switch typeName {
	case "integer":
		return builtinTypeMap["integer"]
	case "text":
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar")
	case "numeric":
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "numeric")
	case "boolean":
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryBoolean, "bool")
	default:
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
	}
}

// functionArgumentArrayType wraps a parsed scalar argument type in an array type once per
// array dimension declared on a CREATE FUNCTION or MACRO argument.
//
// Examples include text[] or text[][]. Function arguments carry their array-ness in the
// SQLType itself, unlike table columns which record it on Column.IsArray and
// Column.ArrayDimensions, so the overload resolver can tell a call to f(text) from a call
// to f(text[]). The element type is preserved verbatim, so a modified or qualified base
// type keeps its identity. A zero dimension count returns the element type unchanged.
//
// Takes elementType (sqlmodel.SQLType) which is the scalar (non-array) argument type.
// Takes dimensions (int) which is the number of trailing [] suffixes on the argument.
//
// Returns sqlmodel.SQLType which is elementType wrapped in that many array layers.
func functionArgumentArrayType(elementType sqlmodel.SQLType, dimensions int) sqlmodel.SQLType {
	wrapped := elementType
	for range dimensions {
		wrapped = newArrayType(wrapped)
	}
	return wrapped
}

// untypedArgumentType returns the type of a macro parameter declared without one, which
// accepts an argument of any type.
//
// Returns sqlmodel.SQLType which is the unnamed unknown type.
func untypedArgumentType() sqlmodel.SQLType {
	return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")
}
