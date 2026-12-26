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

package minibq

import (
	"context"
	"errors"
	"fmt"

	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_ast"
	"seagull.sh/seagull/sdk/dialect/dialect_kit"
)

const (
	// Name is the dialect's name and family.
	Name = "minibq"

	// defaultDataset is the dataset an unqualified table name resolves in.
	defaultDataset = "dataset"

	// maxParameters is the most parameters one statement binds.
	maxParameters = 10_000

	// expressionFeatures is the set of expression kinds minibq supports.
	expressionFeatures = dialect_ast.SQLFeatureBinaryComparison | dialect_ast.SQLFeatureBinaryArithmetic
)

// Dialect implements the minibq SQL rules. Its zero value is ready to use.
type Dialect struct {
	// limits holds the token budget of one statement.
	limits dialect_kit.Limits
}

var (
	_ dialect_kit.DialectPort = (*Dialect)(nil)

	// errNotAQuery reports a CREATE TABLE passed to AnalyseQuery.
	errNotAQuery = errors.New("minibq: CREATE TABLE is not a query")
)

// New returns the minibq dialect as the Dialect the generator takes.
//
// Returns dialect.Dialect which holds it.
func New() dialect.Dialect {
	return dialect_kit.Wrap(&Dialect{limits: dialect_kit.Limits{}})
}

// Info describes minibq's syntax and capabilities.
//
// Returns dialect_kit.Info which the caller may keep or modify.
func (*Dialect) Info() dialect_kit.Info {
	placeholder := dialect.PlaceholderSigil{Prefix: parameterSigil, Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNamed}
	info := dialect_kit.Info{}
	info.Name = Name
	info.Family = Name
	info.Comments = dialect_ast.CommentStyle{LinePrefix: lineCommentPrefix}
	info.Lexical = newLexicalRules()
	info.Placeholders = dialect.Placeholders{NamePrefix: "", CountsBare: false, Execution: placeholder, Positional: dialect.PlaceholderSigil{}, Sigils: []dialect.PlaceholderSigil{placeholder}}
	info.IdentifierQuote = dialect_kit.IdentifierQuote{Open: "`", Close: "`"}
	info.Lists.EmptyMembership = "IN UNNEST([])"
	info.Lists.EmptyExclusion = "NOT IN UNNEST([])"
	info.Pagination.Limit = dialect_kit.Affix{Before: "LIMIT ", After: ""}
	info.Pagination.Offset = dialect_kit.Affix{Before: "OFFSET ", After: ""}
	info.MaxParameters = maxParameters
	info.SchemaSearchPath = []string{defaultDataset}
	info.Expressions = expressionFeatures
	info.SchemaRules = dialect_kit.UnnamedSchemaRules{}
	return info
}

// ParseStatements parses a minibq script into statements.
//
// Takes sql (string) which is the script.
//
// Returns statements ([]dialect_ast.ParsedStatement) which holds the parsed statements in
// source order.
// Returns err (error) when parsing detects cancellation, invalid SQL or an exceeded token
// budget. A parser panic returns an error matching seagull.ErrPanic.
func (d *Dialect) ParseStatements(ctx context.Context, sql string) (statements []dialect_ast.ParsedStatement, err error) {
	defer func() { dialect_kit.Recover(ctx, "minibq: parse statements", recover(), &statements, &err) }()

	lexed, err := dialect_kit.LexStatements(ctx, lexicalRules, sql, tokenise, kindEnd, d.limits.TokensPerStatement())
	if err != nil {
		return nil, err
	}
	statements = make([]dialect_ast.ParsedStatement, 0, len(lexed))
	for _, entry := range lexed {
		if cause := context.Cause(ctx); cause != nil {
			return nil, cause
		}
		if entry.OverBudget {
			return nil, dialect_kit.TokenBudgetExceeded(d.limits.TokensPerStatement())
		}
		reader := &parser{cursor: dialect_kit.NewCursor(entry.Tokens, kindWord, kindEnd)}
		parsed, err := reader.parse()
		if err != nil {
			return nil, err
		}
		parsed.source = sql
		statements = append(statements, dialect_ast.ParsedStatement{Raw: parsed, Location: entry.Span.Start, Length: entry.Span.End - entry.Span.Start})
	}
	return statements, nil
}

// ApplyDDL builds a schema change for a minibq CREATE TABLE statement.
//
// Takes parsed (dialect_ast.ParsedStatement) which is a statement from ParseStatements.
//
// Returns change (*dialect_ast.SchemaChange) which creates the table, or is nil for a
// query.
// Returns err (error) when cancelled or given a foreign statement. A panic returns an
// error matching seagull.ErrPanic.
func (*Dialect) ApplyDDL(ctx context.Context, _ dialect_kit.DDLTypeLookup, parsed dialect_ast.ParsedStatement) (change *dialect_ast.SchemaChange, err error) {
	defer func() { dialect_kit.Recover(ctx, "minibq: apply DDL", recover(), &change, &err) }()

	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	raw, err := ownStatement(parsed)
	if err != nil || raw.creation == nil {
		return nil, err
	}
	created := dialect_ast.NewCreateTable(dialect.TableName{Schema: "", Name: raw.creation.table})
	for _, column := range raw.creation.columns {
		created.Columns = append(created.Columns, dialect.NewColumn(column.name, normaliseTypeName(column.typeName), !column.notNull))
	}
	return dialect_ast.NewSchemaChange(created), nil
}

// AnalyseQuery records the table, expressions, parameters and spans of a query.
//
// Takes parsed (dialect_ast.ParsedStatement) which is a statement from ParseStatements.
//
// Returns analysis (*dialect_ast.RawQueryAnalysis) which describes a SELECT or INSERT.
// Returns err (error) when cancelled or given a foreign statement or DDL. A panic returns
// an error matching seagull.ErrPanic.
func (*Dialect) AnalyseQuery(ctx context.Context, _ *dialect.Catalogue, parsed dialect_ast.ParsedStatement) (analysis *dialect_ast.RawQueryAnalysis, err error) {
	defer func() { dialect_kit.Recover(ctx, "minibq: analyse query", recover(), &analysis, &err) }()

	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	raw, err := ownStatement(parsed)
	if err != nil {
		return nil, err
	}
	switch {
	case raw.selection != nil:
		return analyseSelect(raw, parsed.Location), nil
	case raw.insertion != nil:
		return analyseInsert(raw, parsed.Location), nil
	default:
		return nil, errNotAQuery
	}
}

// NormaliseTypeName turns a type name into a structured type.
//
// Takes name (string) which is the type's name in any case.
//
// Returns dialect.SQLType which has the unknown category if minibq has no type by name.
func (*Dialect) NormaliseTypeName(name string, _ ...int) dialect.SQLType {
	return normaliseTypeName(name)
}

// BinaryResult leaves every binary operator to the analyser's structural default.
//
// Returns dialect.SQLType which is unset.
// Returns dialect.FunctionNullableBehaviour which the analyser ignores.
// Returns bool which is always false.
func (*Dialect) BinaryResult(_ string, _, _ dialect.SQLType) (dialect.SQLType, dialect.FunctionNullableBehaviour, bool) {
	return dialect.SQLType{}, dialect.FunctionNullableReturnsNullOnNull, false
}

// UnaryResult leaves every prefix operator to the analyser's structural default.
//
// Returns dialect.SQLType which is unset.
// Returns dialect.FunctionNullableBehaviour which the analyser ignores.
// Returns bool which is always false.
func (*Dialect) UnaryResult(_ string, _ dialect.SQLType) (dialect.SQLType, dialect.FunctionNullableBehaviour, bool) {
	return dialect.SQLType{}, dialect.FunctionNullableReturnsNullOnNull, false
}

// CoreTypes returns the types the analyser gives the values it types itself.
//
// Returns dialect_kit.CoreTypes which uses BOOL for predicates, STRING for text and INT64
// for counts and row IDs. The JSON and void types are unknown.
func (*Dialect) CoreTypes() dialect_kit.CoreTypes {
	return coreTypes()
}

// PromoteType prefers known types, widens integers or floats within their category and
// promotes across numeric categories.
//
// Takes left (dialect.SQLType) which is the first operand's type.
// Takes right (dialect.SQLType) which is the second operand's type.
//
// Returns dialect.SQLType which is the promoted type, or left if no rule applies.
func (*Dialect) PromoteType(left, right dialect.SQLType) dialect.SQLType {
	return dialect_kit.Promote(left, right, promotion...)
}

// CanImplicitCast reports whether minibq converts one type to another without a cast.
//
// Takes from (dialect.SQLType) which is the source type.
// Takes to (dialect.SQLType) which is the target type.
//
// Returns bool which is true when the conversion is implicit.
func (*Dialect) CanImplicitCast(from, to dialect.SQLType) bool {
	return canImplicitCast(from, to)
}

// BuiltinFunctions returns the built-in functions.
//
// Returns *dialect_ast.FunctionCatalogue which maps function names to signatures.
func (*Dialect) BuiltinFunctions() *dialect_ast.FunctionCatalogue {
	return functionCatalogue()
}

// BuiltinTypes returns the built-in types.
//
// Returns *dialect_ast.TypeCatalogue which maps type names to structured types.
func (*Dialect) BuiltinTypes() *dialect_ast.TypeCatalogue {
	return &dialect_ast.TypeCatalogue{Types: builtinTypes()}
}

// TableValuedFunctionColumns returns nil because minibq has no table-valued functions.
//
// Returns []dialect_ast.ScopedColumn which is always nil.
func (*Dialect) TableValuedFunctionColumns(_ string) []dialect_ast.ScopedColumn {
	return nil
}

// ownStatement unwraps a statement ParseStatements produced.
//
// Takes parsed (dialect_ast.ParsedStatement) which is the statement.
//
// Returns *statement which is the minibq statement.
// Returns error which wraps dialect_kit.ErrForeignStatement for another dialect's
// statement.
func ownStatement(parsed dialect_ast.ParsedStatement) (*statement, error) {
	raw, isOwn := parsed.Raw.(*statement)
	if !isOwn || raw == nil {
		return nil, fmt.Errorf("%w: %T", dialect_kit.ErrForeignStatement, parsed.Raw)
	}
	return raw, nil
}
