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
	"errors"
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/dialect/duckdb/lexical"
	"seagull.sh/seagull/internal/sqlmodel"
)

// columnsMatcher is the name of the COLUMNS(...) column matcher.
const columnsMatcher = "columns"

var (
	// ddlHandlers dispatches each statementKind to its DDL parsing handler.
	ddlHandlers = [statementKindCount]ddlHandler{
		statementKindCreateTable: func(statementParser *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseCreateTable(engine)
		},
		statementKindDropTable: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseDropTable()
		},
		statementKindAlterTable: func(statementParser *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseAlterTable(engine)
		},
		statementKindCreateView: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseCreateView()
		},
		statementKindDropView: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseDropView()
		},
		statementKindAlterView: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseAlterView()
		},
		statementKindCreateIndex: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseCreateIndex()
		},
		statementKindDropIndex: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseDropIndex()
		},
		statementKindCreateType: func(statementParser *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseCreateType(engine)
		},
		statementKindAlterType: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseAlterType()
		},
		statementKindDropType: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseDropType()
		},
		statementKindCreateFunction: func(statementParser *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseCreateMacro(engine)
		},
		statementKindDropFunction: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseDropFunction()
		},
		statementKindCreateMacro: func(statementParser *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseCreateMacro(engine)
		},
		statementKindDropMacro: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseDropFunction()
		},
		statementKindCreateSchema: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseCreateSchema()
		},
		statementKindDropSchema: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseDropSchema()
		},
		statementKindCreateSequence: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseCreateSequence()
		},
		statementKindDropSequence: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseDropSequence()
		},
		statementKindSessionPath: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseSessionPath()
		},
		statementKindComment: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return statementParser.parseComment()
		},
		statementKindInstall: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return nil, statementParser.parseInstall()
		},
		statementKindLoad: func(statementParser *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return nil, statementParser.parseLoad()
		},
	}
)

// statementVerbs lists the words a DuckDB statement may start with whose statement the
// analyser does not read, such as transaction control, settings and maintenance, so a
// query file may hold one, while a statement starting with any other word is rejected.
var statementVerbs = map[string]struct{}{
	"ABORT": {}, "ALTER": {}, "ANALYZE": {}, "ATTACH": {}, "BEGIN": {}, "CALL": {}, "CHECKPOINT": {},
	"COMMENT": {}, "COMMIT": {}, "COPY": {}, keywordCREATE: {}, "DEALLOCATE": {}, "DESC": {}, "DESCRIBE": {},
	"DETACH": {}, keywordDROP: {}, "END": {}, "EXECUTE": {}, "EXPLAIN": {}, "EXPORT": {}, "FORCE": {},
	"IMPORT": {}, keywordINSTALL: {}, keywordLOAD: {}, "MERGE": {}, "PRAGMA": {}, "PREPARE": {}, "RESET": {},
	"ROLLBACK": {}, keywordSET: {}, "SHOW": {}, "START": {}, "SUMMARIZE": {}, "TRUNCATE": {}, "UPDATE": {},
	"USE": {}, "VACUUM": {}, keywordWITH: {},
}

var (
	// runOnRules names the words that open a DuckDB statement, for finding a statement that
	// runs on into the next one because the semicolon between them is missing.
	runOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE:  runOnCreated,
			"ALTER":        runOnAltered,
			keywordDROP:    runOnDropped,
			"COMMENT":      {keywordON},
			keywordINSTALL: nil,
			keywordLOAD:    nil,
			"FORCE":        {keywordINSTALL},
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}

	// queryRunOnRules are runOnRules for a statement holding a query, such as CREATE VIEW
	// ... AS SELECT, whose select list may name a column install or load at the start of a
	// line, so only the words that name what they create, alter or drop open a statement
	// there.
	queryRunOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE: runOnCreated,
			"ALTER":       runOnAltered,
			keywordDROP:   runOnDropped,
			"COMMENT":     {keywordON},
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}

	// alterTableRunOnRules are runOnRules for an ALTER TABLE, whose actions open with ALTER
	// and DROP followed by a column name, which may be a word such as type, and whose added
	// column may be named install or load.
	alterTableRunOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE: runOnCreated,
			"ALTER":       {keywordTABLE},
			keywordDROP:   {keywordTABLE},
			"COMMENT":     {keywordON},
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}

	// runOnCreated names the words a CREATE statement opens with.
	runOnCreated = []string{"OR", "TEMP", "TEMPORARY", "PERSISTENT", keywordTABLE, "VIEW", "INDEX", keywordUNIQUE,
		keywordTYPE, "FUNCTION", keywordMACRO, keywordSCHEMA, "SEQUENCE", "SECRET"}

	// runOnAltered names the objects an ALTER statement opens with.
	runOnAltered = []string{keywordTABLE, "VIEW", "SEQUENCE", keywordTYPE}

	// runOnDropped names the objects a DROP statement opens with.
	runOnDropped = []string{keywordTABLE, "VIEW", "INDEX", keywordTYPE, "FUNCTION", keywordMACRO, keywordSCHEMA,
		"SEQUENCE", "SECRET"}

	// queryWords are the words that, outside any parentheses, show a statement holds a
	// query.
	queryWords = map[string]struct{}{keywordSELECT: {}, keywordFROM: {}, keywordVALUES: {}, keywordPIVOT: {}, keywordUNPIVOT: {}}
)

// Option configures a DuckDB dialect.
//
// Options apply in the order given, and a flavour applies its own before the caller's.
// Every registering option is additive, as follows:
//   - extra types merge, a later entry replacing an earlier one of the same name.
//   - extra-function registrations run in order after the built-in catalogue.
//   - the type, cast and promote hooks chain, the most recently added consulted first, so
//     a caller's hook can override a flavour's while a hook that returns nil falls
//     through to the earlier hooks and then to the built-in rules.
//
// WithName and the limit options set a single value, the last one winning.
type Option func(*settings)

// Options constructs options for the common dialect settings.
var Options dialectkit.CommonOptions[*settings, *FunctionCatalogueBuilder, Option]

// Dialect is the DuckDB implementation of dialect.DialectPort.
type Dialect struct {
	// functions holds the resolved function catalogue for this engine.
	functions *ast.FunctionCatalogue

	// types holds the resolved type catalogue for this engine.
	types *ast.TypeCatalogue

	// typeResolver normalises type names through the hooks, the extra types and the built-in
	// types.
	typeResolver *typeResolver

	// promotion is the dialect's promotion ladder, the caller's hooks first, built once from
	// the settings.
	promotion []dialectkit.PromotionStep

	// settings holds the dialect configuration applied to this engine.
	settings settings

	// initErr records a built-in spec that did not decode while New built the function
	// catalogue. ApplyDDL and AnalyseQuery return it, since New returns no error.
	initErr error

	// info describes the dialect. Info hands out copies, so the engine reads it directly.
	info dialect.Info
}

// ConcurrentQueryAnalysis reports whether separate statements can be analysed
// concurrently.
//
// Returns bool which reports whether separate queries may run concurrently.
func (engine *Dialect) ConcurrentQueryAnalysis() bool { return !engine.settings.SerialQueryHooks }

// New creates the DuckDB dialect, named duckdb and in the duckdb family.
//
// Takes options (...Option) which configure the dialect's name, parser limits, types,
// functions and hooks. See Option for how they combine.
//
// Returns *Dialect which is the configured dialect.
func New(options ...Option) *Dialect {
	configured := settings{}
	configured.Name = "duckdb"
	configured.ServerVersions = dialect.BuiltinServerInfo(Family).Versions
	for _, option := range options {
		option(&configured)
	}

	serverVersion, versionErr := configured.ServerVersions.Resolve(configured.ServerVersion)
	if versionErr != nil {
		versionErr = fmt.Errorf("%s: %w", configured.Name, versionErr)
	}
	types := buildTypeCatalogue(configured.ExtraTypes)
	functions, initErr := buildFunctionCatalogue(configured.ExtraFunctions, types)
	return &Dialect{
		settings:     configured,
		initErr:      errors.Join(versionErr, initErr),
		info:         describe(configured.Name, serverVersion, configured.ServerVersions),
		types:        types,
		functions:    functions,
		typeResolver: newTypeResolver(configured.TypeNormaliserHooks, configured.ExtraTypes),
		promotion:    append([]dialectkit.PromotionStep{dialectkit.PromotionHooks(configured.PromoteTypeHooks)}, promotionLadder...),
	}
}

// Info describes the DuckDB dialect, with dollar-numbered parameters, the main default
// schema, RETURNING support and the DuckDB expression set, which adds lambdas and struct
// field access to the PostgreSQL-like base.
//
// Returns dialect.Info which describes the dialect, a copy the caller may change.
func (engine *Dialect) Info() dialect.Info {
	return engine.info.Clone()
}

// ParseStatements tokenises and classifies SQL statements for DuckDB.
//
// A statement holding more tokens than the per-statement budget keeps only the tokens
// read before the budget was reached, enough to classify it, and ApplyDDL and
// AnalyseQuery refuse it. A panic while tokenising or classifying fails the call rather
// than the caller, because it is returned as a dialectkit.PanicError, and its stack is
// logged once at Warn through the context's logger.
//
// Takes sql (string) which is the source text containing one or more statements.
//
// Returns results ([]ast.ParsedStatement) which is the ordered list of parsed statements
// with classification metadata.
// Returns error when tokenising fails, the call panics, or the context is cancelled.
func (engine *Dialect) ParseStatements(ctx context.Context, sql string) (results []ast.ParsedStatement, err error) {
	defer func() { dialectkit.Recover(ctx, "duckdb: parse statements", recover(), &results, &err) }()

	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return nil, ctxErr
	}
	statements, err := engine.lexStatements(ctx, sql)
	if err != nil {
		return nil, err
	}

	results = make([]ast.ParsedStatement, 0, len(statements))
	for _, statement := range statements {
		results = append(results, ast.ParsedStatement{
			Raw: &parsedStatement{
				source:     sql,
				tokens:     statement.Tokens,
				start:      statement.Span.Start,
				end:        statement.Span.End,
				kind:       classifyStatement(statement.Tokens),
				overBudget: statement.OverBudget,
			},
			Location: statement.Span.Start,
			Length:   statement.Span.End - statement.Span.Start,
		})
	}

	return results, nil
}

// ddlProtocol selects the native DDL grammar and preserves this family's error order.
var ddlProtocol = dialectkit.Protocol[*Dialect, *parsedStatement, *parser]{
	Operation: "duckdb: apply DDL",
	Ready: func(ctx context.Context, engine *Dialect) error {
		if engine.initErr != nil {
			return engine.initErr
		}
		return context.Cause(ctx)
	},
	Handles: func(_ *Dialect, parsed *parsedStatement) bool {
		return int(parsed.kind) < len(ddlHandlers) && ddlHandlers[parsed.kind] != nil
	},
	Boundary: func(ctx context.Context, _ *Dialect, parsed *parsedStatement) error {
		window := dialectkit.TokenWindow[tokenKind]{Source: parsed.source, Tokens: parsed.tokens, Start: parsed.start, End: parsed.end, Truncated: parsed.overBudget}
		return window.CheckRunOn(ctx, ddlBoundaryRules(parsed), tokenEOF, statementTokens)
	},
	Size: func(engine *Dialect, parsed *parsedStatement) error {
		return engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, engine.settings.Limits.TokensPerStatement())
	},
	Parser: func(ctx context.Context, engine *Dialect, parsed *parsedStatement) (*parser, error) {
		return engine.newStatementParser(dialectkit.WalkGuard(ctx, len(parsed.tokens)), parsed), nil
	},
	Run: func(engine *Dialect, parsed *parsedStatement, p *parser) (*ast.SchemaChange, error) {
		return ddlHandlers[parsed.kind](p, engine)
	},
	End:    func(p *parser, _ *parsedStatement) error { return p.RequireStatementEnd(tokenSemicolon) },
	Syntax: func(p *parser) error { return p.syntaxError() },
	After: func(_ *Dialect, _ *parsedStatement, p *parser, mutation *ast.SchemaChange) (*ast.SchemaChange, error) {
		if p.statement.unmodelled != nil {
			return nil, p.statement.unmodelled
		}
		return mutation, nil
	},
	Unhandled: nil,
	Failed:    nil,
	Checks:    [2]dialectkit.DDLCheck{dialectkit.CheckBoundary, dialectkit.CheckSize},
}

// ddlBoundaryRules selects the missing-separator grammar for a parsed statement.
//
// Takes parsed (*parsedStatement) which supplies the native kind and retained tokens.
//
// Returns *dialectkit.RunOnRules[tokenKind] which is nil for a grammar that owns its
// body.
func ddlBoundaryRules(parsed *parsedStatement) *dialectkit.RunOnRules[tokenKind] {
	if parsed.kind == statementKindCreateMacro || parsed.kind == statementKindCreateFunction {
		return nil
	}
	rules := &runOnRules
	switch {
	case parsed.kind == statementKindAlterTable:
		rules = &alterTableRunOnRules
	case holdsQuery(parsed.tokens):
		rules = &queryRunOnRules
	}
	return rules
}

// ApplyDDL parses a DDL statement into a catalogue change.
//
// Cancellation returns the context's cause before dispatch or during parsing. Handled
// statements exceeding the token budget fail before parsing. A missing separator between
// statements is a syntax error.
//
// A parser or hook panic returns a dialectkit.PanicError and logs its stack once at Warn.
//
// Takes statement (ast.ParsedStatement) which is the DDL statement to apply.
//
// Returns mutation (*ast.SchemaChange) which describes the mutation, or nil when the
// statement produces none.
// Returns error when the statement was parsed by another dialect, the statement is
// malformed, runs on into the next one or is over the token budget, the handler panics,
// the context is cancelled, or the built-in function catalogue did not decode.
func (engine *Dialect) ApplyDDL(
	ctx context.Context,
	_ dialect.DDLTypeLookup, statement ast.ParsedStatement,
) (mutation *ast.SchemaChange, err error) {
	return dialectkit.ApplyDDL(ctx, engine, statement, &ddlProtocol)
}

// BuiltinFunctions returns the DuckDB built-in function catalogue.
//
// Returns *ast.FunctionCatalogue which holds the builtin functions.
func (engine *Dialect) BuiltinFunctions() *ast.FunctionCatalogue {
	return engine.functions
}

// BuiltinTypes returns the DuckDB built-in type catalogue.
//
// Returns *ast.TypeCatalogue which holds the builtin types.
func (engine *Dialect) BuiltinTypes() *ast.TypeCatalogue {
	return engine.types
}

// NormaliseTypeName resolves a raw type name to a structured SQLType.
//
// Takes name (string) which is the raw type name to normalise.
// Takes modifiers (...int) which are optional type modifiers.
//
// Returns sqlmodel.SQLType which is the normalised type.
func (engine *Dialect) NormaliseTypeName(name string, modifiers ...int) sqlmodel.SQLType {
	return engine.typeResolver.normalise(name, modifiers...)
}

// TableValuedFunctionColumns returns output columns for a known table-valued function.
//
// Takes functionName (string) which is the table-valued function name.
//
// Returns []ast.ScopedColumn which is a copy of the columns for the named function, or
// nil when the name is unknown.
func (*Dialect) TableValuedFunctionColumns(functionName string) []ast.ScopedColumn {
	columns, exists := tableValuedFunctionColumns[functionName]
	if !exists {
		return nil
	}
	result := make([]ast.ScopedColumn, len(columns))
	copy(result, columns)
	return result
}

// TableValuedFunctionFromCatalogue resolves user-defined functions returning composite or
// set-of types by looking up the function signature and return type in the catalogue.
//
// A name qualified by a schema, such as reports.f, is looked up in that schema alone, and
// an unqualified name in each schema on the catalogue's search path in turn, so the first
// schema on the path that holds the function decides its columns. A table macro's columns
// are typed by analysing its body, whose walk stops with the context's cause once ctx is
// done. A panic while the body is analysed, such as a parser bug or a panicking hook, is
// returned as a dialectkit.PanicError, and its stack is logged once at Warn through the
// context's logger.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the catalogue to search. A nil catalogue
// holds no functions.
// Takes functionName (string) which is the function name to look up, optionally qualified
// by its schema.
//
// Returns result (dialect.TableFunctionResult) which holds the resolved fields and any
// declared row type.
// Returns error when typing a table macro's body panics or the context is cancelled.
func (engine *Dialect) TableValuedFunctionFromCatalogue(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	functionName string,
	_ dialect.FunctionOverloadSelector,
) (result dialect.TableFunctionResult, err error) {
	defer func() {
		dialectkit.Recover(ctx, "duckdb: table-valued function columns", recover(), &result, &err)
	}()

	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return dialect.TableFunctionResult{}, ctxErr
	}
	schemaName, bareName := "", functionName
	if qualifier, name, qualified := strings.Cut(functionName, "."); qualified {
		schemaName, bareName = qualifier, name
	}
	for schema, signatures := range catalogue.FunctionsOnPath(schemaName, bareName) {
		for _, signature := range signatures {
			if signature == nil || !signature.ReturnsSet {
				continue
			}
			recorded := resolveCompositeColumns(catalogue, schema, signature.ReturnType)
			if recorded == nil {
				continue
			}
			columns := engine.typeTableMacroColumns(ctx, catalogue, signature, recorded)
			if ctxErr := context.Cause(ctx); ctxErr != nil {
				return dialect.TableFunctionResult{}, ctxErr
			}
			return dialect.TableFunctionResult{Columns: columns, RowType: nil}, nil
		}
	}
	return dialect.TableFunctionResult{}, nil
}

// PromoteType consults promotion hooks, then widens integer or float types within the
// same category, and across numeric categories prefers a float, then a decimal. Other
// pairs keep the left type.
//
// Takes left (sqlmodel.SQLType) which is the left-hand operand type.
// Takes right (sqlmodel.SQLType) which is the right-hand operand type.
//
// Returns sqlmodel.SQLType which is the promoted type.
func (engine *Dialect) PromoteType(left sqlmodel.SQLType, right sqlmodel.SQLType) sqlmodel.SQLType {
	return dialectkit.Promote(left, right, engine.promotion...)
}

// CanImplicitCast reports whether DuckDB allows implicit conversion between types.
//
// A DECIMAL converts to a floating-point type, as DuckDB passes a fraction literal such
// as 0.5 to a function taking a DOUBLE, and a VARCHAR converts to JSON, as DuckDB reads a
// VARCHAR argument of a JSON function as a JSON document.
//
// Takes from (sqlmodel.SQLType) which is the source type.
// Takes to (sqlmodel.SQLType) which is the destination type.
//
// Returns bool which is true when an implicit cast is allowed.
func (engine *Dialect) CanImplicitCast(
	from sqlmodel.SQLType,
	to sqlmodel.SQLType,
) bool {
	if allowed, answered := dialectkit.FirstHookAnswer(engine.settings.ImplicitCastHooks,
		func(hook func(from, to sqlmodel.SQLType) *bool) *bool { return hook(from, to) }); answered {
		return allowed
	}

	switch {
	case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryFloat:
		return true
	case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryDecimal:
		return true
	case from.Category == sqlmodel.TypeCategoryFloat && to.Category == sqlmodel.TypeCategoryDecimal:
		return true
	case from.Category == sqlmodel.TypeCategoryDecimal && to.Category == sqlmodel.TypeCategoryFloat:
		return true
	case from.Category == sqlmodel.TypeCategoryText && to.Category == sqlmodel.TypeCategoryText:
		return true
	case from.Category == sqlmodel.TypeCategoryText && to.Category == sqlmodel.TypeCategoryJSON:
		return true
	default:
		return false
	}
}

// CoerceArgument reports DuckDB function-argument conversions from JSON to text and from
// string literals to temporal types.
//
// These conversions never return NULL. Invalid temporal literals fail during binding.
//
// A string literal is untyped until it binds, so DuckDB refuses a call whose overloads
// take it as different temporal types, such as year('2024-01-01') (verified on DuckDB
// 2.0).
//
// Takes argument (dialect.CallArgument) which is the value the call passes.
// Takes parameter (sqlmodel.SQLType) which is the type the parameter declares.
//
// Returns dialect.ArgumentCoercion which says the conversion never gives NULL, and marks
// a string literal untyped.
// Returns bool which is true for a JSON argument to a text parameter and a string literal
// to a temporal one.
func (*Dialect) CoerceArgument(argument dialect.CallArgument, parameter sqlmodel.SQLType) (dialect.ArgumentCoercion, bool) {
	literalToTemporal := argument.Literal && argument.Type.Category == sqlmodel.TypeCategoryText &&
		parameter.Category == sqlmodel.TypeCategoryTemporal
	coerced := literalToTemporal ||
		argument.Type.Category == sqlmodel.TypeCategoryJSON && parameter.Category == sqlmodel.TypeCategoryText
	return dialect.ArgumentCoercion{MayBeNull: false, Untyped: literalToTemporal}, coerced
}

// UntypedArgumentType chooses TIMESTAMPTZ for a placeholder among dates and times.
//
// The overloads at the placeholder's position must all take dates and times, as those of
// date_trunc('day', $1) do. DuckDB types the placeholder from the value bound to it, and
// the driver binds a Go time.Time as a TIMESTAMPTZ, so that overload is the one the call
// runs. Where the overloads take other types, DuckDB refuses a string bound to the
// placeholder as ambiguous, so no type is chosen.
//
// Takes candidates ([]sqlmodel.SQLType) which holds the overloads' declared types.
//
// Returns sqlmodel.SQLType which is TIMESTAMPTZ.
// Returns bool which is false unless every candidate is a date and time and one of them
// is a TIMESTAMPTZ.
func (*Dialect) UntypedArgumentType(candidates []sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	zoned := -1
	for index := range candidates {
		if candidates[index].Category != sqlmodel.TypeCategoryTemporal {
			return sqlmodel.SQLType{}, false
		}
		if candidates[index].Temporal == sqlmodel.TemporalKindTimestamp && candidates[index].TimeZone && zoned < 0 {
			zoned = index
		}
	}
	if zoned < 0 {
		return sqlmodel.SQLType{}, false
	}
	return candidates[zoned], true
}

// CoreTypes returns DuckDB's core types. These are BOOLEAN, VARCHAR, BIGINT for counts,
// JSON and INTEGER for a LIMIT or OFFSET parameter, with no implicit row identifier.
//
// Returns dialect.CoreTypes which holds the core types.
func (*Dialect) CoreTypes() dialect.CoreTypes {
	return coreTypes
}

// BinaryResult types the DuckDB operators whose result differs from the common type of
// their operands. These are temporal arithmetic, ||, / and the JSON arrows.
//
// Takes operator (string) which is the operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is false for an operator left to the structural default.
func (*Dialect) BinaryResult(operator string, left, right sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	return binaryResult(operator, left, right)
}

// UnaryResult types NOT as a boolean that is NULL when its operand is, and leaves every
// other prefix operator to the structural default.
//
// Takes operator (string) which is the operator.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is true for NOT.
func (*Dialect) UnaryResult(operator string, _ sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	return unaryResult(operator)
}

// ResolveFunctionCall resolves a function call using DuckDB overload rules, typing a
// polymorphic built-in by its argument types, and a scalar macro whose body leaves its
// type to its arguments by typing the body with the call's argument types, as DuckDB
// expands a macro at each call.
//
// The walk of each macro body parsed stops with the context's cause once ctx is done. A
// panic while the call is resolved, such as a parser bug or a panicking hook, is returned
// as a dialectkit.PanicError, and its stack is logged once at Warn through the context's
// logger.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds known functions.
// Takes name (string) which is the function name being called.
// Takes schema (string) which scopes the lookup to a schema.
// Takes argumentTypes ([]sqlmodel.SQLType) which describes call argument types in
// declared order.
//
// Returns resolution (*ast.FunctionResolution) which is the resolved overload, or nil
// when no polymorphic rule matches and no macro body types the call.
// Returns error when resolution fails, panics, or the context is cancelled.
func (engine *Dialect) ResolveFunctionCall(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	name string,
	schema string,
	argumentTypes []sqlmodel.SQLType,
) (resolution *ast.FunctionResolution, err error) {
	defer func() {
		dialectkit.Recover(ctx, "duckdb: resolve function call", recover(), &resolution, &err)
	}()

	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return nil, ctxErr
	}
	if schema == "" {
		switch strings.ToLower(name) {
		case "coalesce", "greatest", "least":
			return engine.resolveCommonArgument(argumentTypes, sqlmodel.FunctionNullableCalledOnNull), nil
		case "ifnull":
			return engine.resolveFallback(argumentTypes), nil
		case "mod":
			return engine.resolveCommonArgument(argumentTypes, sqlmodel.FunctionNullableReturnsNullOnNull), nil
		}
	}
	resolution, err = newFunctionResolver().ResolveFunctionCall(catalogue, name, schema, argumentTypes)
	if err != nil || resolution != nil {
		return resolution, err
	}
	resolution = engine.resolveMacroCall(ctx, catalogue, name, schema, argumentTypes)
	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return nil, ctxErr
	}
	return resolution, nil
}

// newStatementParser returns a parser over a statement's tokens, configured with the
// dialect's limits and types. Its walk, and the walks of the parsers it starts for nested
// constructs, share interrupt, so the whole statement has one walk budget.
//
// Takes interrupt (func() error) which stops the walk, normally a dialectkit.WalkGuard
// over the statement.
// Takes parsed (*parsedStatement) which is the classified statement.
//
// Returns *parser which is ready to walk the statement.
func (engine *Dialect) newStatementParser(interrupt func() error, parsed *parsedStatement) *parser {
	statementParser := engine.newBodyParser(interrupt, parsed.tokens, parsed.source)
	statementParser.statement.highestNumberedPlaceholder = highestPlaceholderNumber(parsed.tokens)
	return statementParser
}

// newBodyParser returns a parser over tokens read from source, such as a macro's body,
// configured with the dialect's limits, types and functions.
//
// Takes interrupt (func() error) which stops the walk, normally a dialectkit.WalkGuard
// over the tokens.
// Takes tokens ([]token) which are the tokens to walk.
// Takes source (string) which is the text the tokens were read from.
//
// Returns *parser which is ready to walk the tokens.
func (engine *Dialect) newBodyParser(interrupt func() error, tokens []token, source string) *parser {
	statementParser := newParser(tokens)
	statementParser.Interrupt = interrupt
	statementParser.maxParseDepth = engine.settings.Limits.ParseDepth()
	statementParser.maxPivotColumns = engine.settings.pivotColumns()
	statementParser.types = engine.typeResolver
	statementParser.functions = engine.functions
	statementParser.source = source
	return statementParser
}

// settings holds configuration for a DuckDB variant. A flavour adds its own types,
// functions and hooks through the options, without forking the parser.
//
// Every option that registers something adds to what earlier options registered, so a
// flavour's own settings survive a caller's options of the same kind.
type settings struct {
	// Common holds the settings shared by base dialects.
	dialectkit.Common[*FunctionCatalogueBuilder]

	// MaxPivotColumns caps the output columns one PIVOT may make. Zero selects
	// maxPivotOutputColumns.
	MaxPivotColumns int
}

// pivotColumns returns the effective limit on a PIVOT's output columns, falling back to
// maxPivotOutputColumns when unset.
//
// Returns int which is the limit.
func (d *settings) pivotColumns() int {
	if d.MaxPivotColumns > 0 {
		return d.MaxPivotColumns
	}
	return maxPivotOutputColumns
}

// ddlHandler parses a DDL statement into a catalogue mutation.
type ddlHandler func(*parser, *Dialect) (*ast.SchemaChange, error)

// dmlAnalyser analyses one DML statement kind.
type dmlAnalyser func(*parser) (*ast.RawQueryAnalysis, error)

var (
	// dmlAnalysers dispatches each analysable statementKind to its analyser.
	dmlAnalysers = [statementKindCount]dmlAnalyser{
		statementKindSelect: (*parser).analyseSelect,
		statementKindInsert: dialectkit.ChangingRows(ast.DataChangeInsert, (*parser).analyseInsert),
		statementKindUpdate: dialectkit.ChangingRows(ast.DataChangeUpdate, (*parser).analyseUpdate),
		statementKindDelete: dialectkit.ChangingRows(ast.DataChangeDelete, (*parser).analyseDelete),
		statementKindValues: (*parser).analyseSelect,
	}

	// promotionLadder is DuckDB's promotion after the hooks.
	//
	// Its steps are a float, then a decimal, across numeric categories, a text type beside
	// any other category, the left type across any other categories, the narrowest signed
	// integer holding a signed and an unsigned one, and the wider of two integers or two
	// floats.
	promotionLadder = []dialectkit.PromotionStep{
		dialectkit.PromoteAcrossNumericCategories,
		textAcrossCategories,
		dialectkit.KeepLeftAcrossCategories,
		dialectkit.IntegersBy(dialectkit.IntegerLadder{
			Beyond: func() sqlmodel.SQLType { return sqlmodel.NewFloatType("float8", widthDouble) },
			Signed: []dialectkit.IntegerRung{
				{Name: "int2", Width: widthSmallint},
				{Name: "int4", Width: widthInteger},
				{Name: "int8", Width: widthBigint},
				{Name: "hugeint", Width: widthHugeint},
			},
		}),
		dialectkit.WiderWithin(sqlmodel.TypeCategoryFloat),
	}
)

// WithMaxPivotColumns sets the most output columns one PIVOT may make, one for each
// combination of its IN lists' values and each aggregate.
//
// The limit bounds the columns a short PIVOT over several long IN lists would make. The
// default (maxPivotOutputColumns) is far above what a generated row type can use. Lower
// it to harden against hostile input or raise it for an unusually wide pivot. Exceeding
// it fails the statement with an error wrapping seagull.ErrLimit, placed at the PIVOT.
//
// Takes limit (int) which is the most output columns. Values below 1 are ignored so the
// default remains in force.
//
// Returns Option which applies the limit to the dialect.
func WithMaxPivotColumns(limit int) Option {
	return func(configured *settings) {
		if limit > 0 {
			configured.MaxPivotColumns = limit
		}
	}
}

// resolveCompositeColumns expands a composite return type into its scoped columns by
// looking the type up in the declaring or target schema.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds all known schemas.
// Takes declaringSchema (*sqlmodel.Schema) which is the function's home schema.
// Takes returnType (sqlmodel.SQLType) which is the composite return type to expand.
//
// Returns []ast.ScopedColumn which is the field list of the matching composite type, or
// nil when no match is found.
func resolveCompositeColumns(
	catalogue *sqlmodel.Catalogue,
	declaringSchema *sqlmodel.Schema,
	returnType sqlmodel.SQLType,
) []ast.ScopedColumn {
	typeName := returnType.EngineName
	if typeName == "" {
		return nil
	}

	searchSchemas := []*sqlmodel.Schema{declaringSchema}
	if returnType.Schema != "" && returnType.Schema != declaringSchema.Name {
		if targetSchema, exists := catalogue.Schemas[returnType.Schema]; exists && targetSchema != nil {
			searchSchemas = []*sqlmodel.Schema{targetSchema}
		}
	}

	for _, schema := range searchSchemas {
		compositeType := schema.CompositeTypes[typeName]
		if compositeType == nil {
			continue
		}
		columns := make([]ast.ScopedColumn, len(compositeType.Fields))
		for index := range compositeType.Fields {
			columns[index] = ast.ScopedColumn{
				Origin:   sqlmodel.ColumnOrigin{},
				Name:     compositeType.Fields[index].Name,
				SQLType:  compositeType.Fields[index].SQLType,
				Nullable: compositeType.Fields[index].Nullable,
			}
		}
		return columns
	}
	return nil
}

// describe builds the description of a DuckDB dialect of a name.
//
// Takes name (string) which is the name the dialect reports.
// Takes serverVersion (dialect.ServerVersion) which is the release the dialect reads SQL
// for.
//
// Takes versions (dialect.ServerVersionRange) which is the supported release range.
//
// Returns dialect.Info which describes the dialect, sharing no slice or map with any
// other description.
func describe(name string, serverVersion dialect.ServerVersion, versions dialect.ServerVersionRange) dialect.Info {
	info := dialect.Info{
		NativeJSONSetting: "",
		Facts: dialect.Facts{
			Comments:         ast.DefaultSQLCommentStyle(),
			Lexical:          lexical.Rules(),
			Name:             name,
			Family:           Family,
			OperatorFeatures: operatorFeatures,
			Identifiers:      sqlmodel.IdentifierCase{Unquoted: sqlmodel.IdentifierFoldingNone, Insensitive: true},
			Placeholders:     placeholderSyntax(),
			Returning:        ast.DataChangeInsert | ast.DataChangeUpdate | ast.DataChangeDelete,
			IdentifierQuote:  dialect.IdentifierQuote{Open: `"`, Close: `"`},
			Drivers:          []string{driverDuckDB},
			ToJSON:           "to_json",
			FloatBits:        dialect.FloatBitsSyntax{Single: "", Double: "", Arrow: ""},
			TextType:         "VARCHAR",
			Filters:          dialect.FilterSyntax{Operators: filterOperators, JSONPathFunctions: jsonPathFunctions, Casts: castForms, CastTypes: castTypes},
			Lists:            listSyntax,
			Pagination:       paginationSyntax,
			Ordering:         dialect.OrderingSyntax{NullsFirstAscending: false, NullsFirstDescending: false, NullsByIsNull: false, DistinctNullsDefaultOnly: false},
			MaxParameters:    maxParameters,
		},
		SchemaSearchPath:    []string{"main"},
		RowIDAliases:        nil,
		SystemColumns:       systemColumns,
		SelectAliases:       selectAliases,
		SelectAliasOperands: selectAliasOperands,
		Expressions: ast.SQLFeaturesBase |
			ast.SQLFeatureScalarSubquery |
			ast.SQLFeatureWindowFunction |
			ast.SQLFeatureArraySubscript |
			ast.SQLFeatureJSONOp |
			ast.SQLFeatureBitwiseOp |
			ast.SQLFeatureLambda |
			ast.SQLFeatureStructFieldAccess |
			ast.SQLFeatureStructConstruction,
		AsyncMutations:               false,
		ScalarFunctionsInFrom:        false,
		UngroupedColumns:             dialect.UngroupedColumnsRejected,
		ViewsFollowTheirTables:       true,
		ComputedTemporalAsText:       false,
		ColumnLists:                  dialect.ColumnListSyntax{ShortCTE: true, SurplusCTE: true, ShortDerived: true, NoDerivedLists: false},
		ViewsOnRename:                dialect.ViewsBreak,
		ViewsOnDrop:                  dialect.ViewsBreak,
		ServerVersion:                serverVersion,
		ServerVersions:               versions,
		SchemaRules:                  dialect.UnnamedSchemaRules{},
		DDL:                          ddlRules(),
		QueryTablesKeepNotNull:       false,
		FunctionOverloads:            false,
		DuplicateUniqueRefused:       true,
		SelectAliasesShadowColumns:   false,
		ForwardSelectAliases:         false,
		TableNameQualifiers:          false,
		NullableCorrelatedSubqueries: false,
		CoalesceTypedUpToNonNullable: false,
		RecursiveTypeSteps:           0,
		BareSelectAliases:            0,
	}
	return info.Clone()
}

// placeholderSyntax describes DuckDB's numbered and named placeholders.
//
// Statements execute with $N placeholders.
//
// Returns dialect.Placeholders which holds the forms.
func placeholderSyntax() dialect.Placeholders {
	return dialect.Placeholders{
		Sigils: []dialect.PlaceholderSigil{
			{Prefix: "$", Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNumbered},
			{Prefix: "?", Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNumbered},
			{Prefix: ":", Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNamed},
			{Prefix: "$", Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNamed},
		},
		Execution:  dialect.PlaceholderSigil{Prefix: "$", Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNumbered},
		Positional: dialect.PlaceholderSigil{},
		NamePrefix: "",
		CountsBare: false,
	}
}

// textAcrossCategories gives the right type where it is text and the left type is of
// another category.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the right type.
// Returns bool which is false unless the right type is text and the left is not.
func textAcrossCategories(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	return right, left.Category != right.Category && right.Category == sqlmodel.TypeCategoryText
}
