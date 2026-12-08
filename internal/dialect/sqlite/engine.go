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

package sqlite

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/dialect/sqlite/lexical"
	"seagull.sh/seagull/internal/sqlmodel"
)

var (
	// ddlHandlers dispatches DDL statement kinds to their parser entry points. A kind with
	// no entry produces no catalogue mutation and is never walked by the parser.
	ddlHandlers = [statementKindUnknown + 1]ddlHandler{
		statementKindCreateTable: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateTable(engine)
		},
		statementKindDropTable: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseDropTable()
		},
		statementKindAlterTable: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseAlterTable(engine)
		},
		statementKindCreateView: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateView()
		},
		statementKindDropView: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseDropView()
		},
		statementKindCreateIndex: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateIndex()
		},
		statementKindDropIndex: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseDropIndex()
		},
		statementKindCreateVirtualTable: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateVirtualTable(engine)
		},
		statementKindCreateTrigger: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateTrigger()
		},
		statementKindDropTrigger: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseDropTrigger()
		},
	}

	// queryAnalysers dispatches DML statement kinds to their analysers. A kind with no entry
	// yields an empty analysis and is never walked by the parser.
	queryAnalysers = [statementKindUnknown + 1]queryAnalyser{
		statementKindSelect: (*parser).analyseSelect,
		statementKindInsert: dialectkit.ChangingRows(ast.DataChangeInsert, (*parser).analyseInsert),
		statementKindUpdate: dialectkit.ChangingRows(ast.DataChangeUpdate, (*parser).analyseUpdate),
		statementKindDelete: dialectkit.ChangingRows(ast.DataChangeDelete, (*parser).analyseDelete),
		statementKindValues: (*parser).analyseSelect,
		statementKindPragma: (*parser).analysePragma,
	}

	// runnableStatementWords lists the words that open a statement SQLite runs that has no
	// query for the analyser to read, such as a PRAGMA or a transaction statement. A
	// statement opening with any other word that no analyser takes is not SQLite.
	runnableStatementWords = map[string]bool{
		"ALTER": true, "ANALYZE": true, "ATTACH": true, "BEGIN": true, "COMMIT": true, keywordCREATE: true,
		"DETACH": true, keywordDROP: true, "END": true, "EXPLAIN": true, "PRAGMA": true, "REINDEX": true,
		"RELEASE": true, "ROLLBACK": true, "SAVEPOINT": true, "VACUUM": true,
	}
)

var (
	// runOnRules names the words that open a statement, for finding a migration statement
	// that runs on into the next one because the semicolon between them is missing.
	runOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE: nil,
			"ALTER":       {keywordTABLE},
			keywordDROP:   {keywordTABLE, "VIEW", "INDEX", "TRIGGER"},
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}

	// alterTableRunOnRules are runOnRules for an ALTER TABLE, whose DROP action names a
	// column, which may be a word such as index.
	alterTableRunOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE: nil,
			"ALTER":       {keywordTABLE},
			keywordDROP:   {keywordTABLE},
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}
)

// Option configures a SQLite dialect.
//
// Options apply in the order given. Every registering option is additive. Extra types
// merge, a later entry replacing an earlier one of the same name. Extra-function
// registrations run in order after the built-in catalogue. The type, cast and promote
// hooks chain, the most recently added consulted first, so a later hook can override an
// earlier one while a hook that returns nil falls through to the earlier hooks and then
// to the built-in rules. WithName and the limit options set a single value, the last one
// winning.
type Option func(*settings)

// Options constructs options for the common dialect settings.
var Options dialectkit.CommonOptions[*settings, *FunctionCatalogueBuilder, Option]

// Dialect is the SQLite implementation of dialect.DialectPort.
type Dialect struct {
	// functions catalogues the SQLite built-in functions plus any extra signatures supplied
	// through the options.
	functions *ast.FunctionCatalogue

	// types catalogues the SQLite built-in storage classes and affinities plus any extra
	// definitions supplied through the options.
	types *ast.TypeCatalogue

	// typeResolver normalises type names through the hooks, the extra types and the built-in
	// types.
	typeResolver *typeResolver

	// initError is the error building the dialect met, such as a built-in function catalogue
	// that did not decode, which ApplyDDL and AnalyseQuery return. It is nil when the
	// dialect was built whole.
	initError error

	// promotion is the dialect's promotion ladder, the caller's hooks first, built once from
	// the settings.
	promotion []dialectkit.PromotionStep

	// settings holds the dialect configuration applied to this engine.
	settings settings

	// serverVersion is the release of the server the engine reads SQL for, as the settings
	// resolve it.
	serverVersion dialect.ServerVersion
}

// ConcurrentQueryAnalysis reports whether separate statements can be analysed
// concurrently.
//
// Returns bool which reports whether separate queries may run concurrently.
func (engine *Dialect) ConcurrentQueryAnalysis() bool { return !engine.settings.SerialQueryHooks }

// New creates the SQLite dialect, named sqlite and in the sqlite family.
//
// An error building the built-in function catalogue does not stop New. The functions that
// decoded are registered, and ApplyDDL and AnalyseQuery return the error.
//
// Takes options (...Option) which configure the dialect's name, parser limits, types,
// functions and hooks. See Option for how they combine.
//
// Returns *Dialect which is the configured dialect.
func New(options ...Option) *Dialect {
	return newDialect(builtinFunctionSpec, options...)
}

// newDialect creates the SQLite dialect with the built-in function catalogue loadSpec
// gives.
//
// Takes loadSpec (func() (*dialectkit.FunctionSpec, error)) which decodes the built-in
// function catalogue.
// Takes options (...Option) which configure the dialect.
//
// Returns *Dialect which is the configured dialect, holding any error loadSpec gave.
func newDialect(loadSpec func() (*dialectkit.FunctionSpec, error), options ...Option) *Dialect {
	configured := settings{}
	configured.Name = "sqlite"
	configured.ServerVersions = dialect.BuiltinServerInfo(Family).Versions
	for _, option := range options {
		option(&configured)
	}

	serverVersion, versionError := configured.ServerVersions.Resolve(configured.ServerVersion)
	if versionError != nil {
		versionError = fmt.Errorf("%s: %w", configured.Name, versionError)
	}
	types := buildTypeCatalogue(configured.ExtraTypes)
	functions, functionsError := buildFunctionCatalogue(loadSpec, configured.ExtraFunctions, types)
	return &Dialect{
		settings:      configured,
		types:         types,
		functions:     functions,
		typeResolver:  newTypeResolver(configured.TypeNormaliserHooks, configured.ExtraTypes),
		initError:     errors.Join(versionError, functionsError),
		serverVersion: serverVersion,
		promotion:     append([]dialectkit.PromotionStep{dialectkit.PromotionHooks(configured.PromoteTypeHooks)}, promotionLadder...),
	}
}

// Info describes the SQLite dialect, which has question-mark parameters with the :name,
// @name and $name forms, the main and temp schemas on the search path, identifiers
// matched regardless of case, the rowid aliases, RETURNING support and the SQLite
// expression set.
//
// Returns dialect.Info which describes the dialect and shares no slice or map with it or
// with any other Info it returns.
func (engine *Dialect) Info() dialect.Info {
	info := dialect.Info{
		NativeJSONSetting: "",
		Facts: dialect.Facts{
			Comments:         ast.DefaultSQLCommentStyle(),
			Lexical:          lexical.Rules(),
			Name:             engine.settings.Name,
			Family:           Family,
			OperatorFeatures: operatorFeatures,
			Identifiers:      sqlmodel.IdentifierCase{Unquoted: sqlmodel.IdentifierFoldingNone, Insensitive: true},
			Placeholders:     placeholders,
			Returning:        ast.DataChangeInsert | ast.DataChangeUpdate | ast.DataChangeDelete,
			IdentifierQuote:  dialect.IdentifierQuote{Open: `"`, Close: `"`},
			Drivers:          drivers,
			ToJSON:           "",
			FloatBits:        dialect.FloatBitsSyntax{Single: "", Double: "", Arrow: ""},
			TextType:         "text",
			Filters:          dialect.FilterSyntax{Operators: nil, JSONPathFunctions: jsonPathFunctions, Casts: castForms, CastTypes: castTypes},
			Lists:            membershipSyntax(engine.serverVersion),
			Pagination:       paginationSyntax,
			Ordering:         dialect.OrderingSyntax{NullsFirstAscending: true, NullsFirstDescending: false, NullsByIsNull: false, DistinctNullsDefaultOnly: false},
			MaxParameters:    maxParameters,
		},
		SchemaSearchPath:    schemaSearchPath,
		RowIDAliases:        rowIDAliases,
		SystemColumns:       nil,
		SelectAliases:       selectAliases,
		SelectAliasOperands: selectAliases,
		Expressions: ast.SQLFeaturesBase |
			ast.SQLFeatureWindowFunction |
			ast.SQLFeatureJSONOp |
			ast.SQLFeatureScalarSubquery |
			ast.SQLFeatureBitwiseOp,
		AsyncMutations:               false,
		ScalarFunctionsInFrom:        false,
		UngroupedColumns:             dialect.UngroupedColumnsNullable,
		ViewsFollowTheirTables:       true,
		ComputedTemporalAsText:       true,
		ColumnLists:                  dialect.ColumnListSyntax{ShortCTE: false, SurplusCTE: false, ShortDerived: false, NoDerivedLists: true},
		ViewsOnRename:                dialect.ViewsFollow,
		ViewsOnDrop:                  dialect.ViewsBreak,
		ServerVersion:                engine.serverVersion,
		ServerVersions:               engine.settings.ServerVersions,
		SchemaRules:                  dialect.UnnamedSchemaRules{},
		DDL:                          ddlRules(),
		QueryTablesKeepNotNull:       false,
		FunctionOverloads:            false,
		DuplicateUniqueRefused:       false,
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

// ParseStatements tokenises and classifies SQL statements for the SQLite dialect.
//
// The context is checked before each statement is tokenised. A statement holding more
// tokens than the dialect's token budget keeps only the tokens within the budget, enough
// to classify it, so one huge statement costs no more than the budget. ApplyDDL and
// AnalyseQuery refuse it where they would walk it. A panic while the statements are split
// or classified is recovered and returned as a dialectkit.PanicError, and its stack is
// logged once at Warn through the context's logger.
//
// Takes sql (string) which is the raw SQL text potentially containing multiple
// statements.
//
// Returns results ([]ast.ParsedStatement) which is one entry per statement found.
// Returns err (error) when tokenising the input fails, splitting or classifying panics,
// or the context is cancelled, when it is the context's cause.
func (engine *Dialect) ParseStatements(ctx context.Context, sql string) (results []ast.ParsedStatement, err error) {
	defer func() { dialectkit.Recover(ctx, "sqlite: parse statements", recover(), &results, &err) }()

	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	statements, err := lexStatements(ctx, sql, engine.settings.Limits.TokensPerStatement())
	if err != nil {
		return nil, err
	}

	results = make([]ast.ParsedStatement, 0, len(statements))
	for _, statement := range statements {
		results = append(results, ast.ParsedStatement{
			Raw: &parsedStatement{
				source:     sql,
				tokens:     statement.Tokens,
				kind:       classifyStatement(statement.Tokens),
				overBudget: statement.OverBudget,
				span:       statement.Span,
			},
			Location: statement.Span.Start,
			Length:   statement.Span.End - statement.Span.Start,
		})
	}

	return results, nil
}

// ddlProtocol selects the native DDL grammar and preserves this family's error order.
var ddlProtocol = dialectkit.Protocol[*Dialect, *parsedStatement, *parser]{
	Operation: "sqlite: apply DDL",
	Ready: func(ctx context.Context, engine *Dialect) error {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		return engine.initError
	},
	Handles: func(_ *Dialect, parsed *parsedStatement) bool {
		return int(parsed.kind) < len(ddlHandlers) && ddlHandlers[parsed.kind] != nil
	},
	Boundary: func(ctx context.Context, _ *Dialect, parsed *parsedStatement) error {
		window := dialectkit.TokenWindow[tokenKind]{Source: parsed.source, Tokens: parsed.tokens, Start: parsed.span.Start, End: parsed.span.End, Truncated: parsed.overBudget}
		return window.CheckRunOn(ctx, ddlBoundaryRules(parsed), tokenEOF, statementTokens)
	},
	Size: func(engine *Dialect, parsed *parsedStatement) error {
		return engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, min(len(parsed.tokens), engine.settings.Limits.TokensPerStatement()))
	},
	Parser: func(ctx context.Context, engine *Dialect, parsed *parsedStatement) (*parser, error) {
		return engine.newStatementParser(dialectkit.WalkGuard(ctx, len(parsed.tokens)), parsed.tokens, nil), nil
	},
	Run: func(engine *Dialect, parsed *parsedStatement, p *parser) (*ast.SchemaChange, error) {
		return ddlHandlers[parsed.kind](p, engine)
	},
	End:    func(p *parser, _ *parsedStatement) error { return p.RequireStatementEnd(tokenSemicolon) },
	Syntax: func(p *parser) error { return p.syntaxError },
	After:  nil,
	Unhandled: func(_ context.Context, _ *Dialect, parsed *parsedStatement) (*ast.SchemaChange, error) {
		return nil, dialectkit.UnsupportedTypeComment(parsed.tokens, tokenIdentifier)
	},
	Failed: dialectkit.DiscardFailedMutation,
	Checks: [2]dialectkit.DDLCheck{dialectkit.CheckBoundary, dialectkit.CheckSize},
}

// ddlBoundaryRules selects the missing-separator grammar for a parsed statement.
//
// Takes parsed (*parsedStatement) which supplies the native kind and retained tokens.
//
// Returns *dialectkit.RunOnRules[tokenKind] which is nil for a grammar that owns its
// body.
func ddlBoundaryRules(parsed *parsedStatement) *dialectkit.RunOnRules[tokenKind] {
	if parsed.kind == statementKindCreateTrigger || parsed.kind == statementKindUnknown {
		return nil
	}
	rules := &runOnRules
	if parsed.kind == statementKindAlterTable {
		rules = &alterTableRunOnRules
	}
	return rules
}

// ApplyDDL parses a DDL statement into a catalogue change.
//
// Cancellation returns the context's cause before dispatch or during parsing. Handled
// statements exceeding the token budget fail before parsing. Trailing tokens are a syntax
// error except in trigger bodies. A stalled walk returns dialectkit.ErrWalkBudget.
//
// A parser or hook panic returns a dialectkit.PanicError and logs its stack once at Warn.
//
// Takes statement (ast.ParsedStatement) which is the parsed DDL statement to apply.
//
// Returns mutation (*ast.SchemaChange) which describes the catalogue change, or nil when
// the statement produces none.
// Returns err (error) when the statement is malformed or was parsed by another dialect,
// exceeds the token budget or the walk budget, the parser panics, the dialect was not
// built whole, or the context is cancelled, when it is the context's cause.
func (engine *Dialect) ApplyDDL(ctx context.Context, _ dialect.DDLTypeLookup, statement ast.ParsedStatement) (mutation *ast.SchemaChange, err error) {
	return dialectkit.ApplyDDL(ctx, engine, statement, &ddlProtocol)
}

// AnalyseQuery performs structural analysis of a DML statement for the SQLite dialect.
//
// The analysis must consume the whole statement. Tokens left after a complete statement
// fail it with a dialectkit.ParseError naming the first of them, so nothing is silently
// dropped. A malformed statement, including one nested past the depth cap, is reported as
// a returned error wrapping the generator's parse or limit sentinel. A panic in the
// analyser, from a parser bug or a type hook, is returned as a dialectkit.PanicError, and
// its stack is logged once at Warn through the context's logger. A statement over the
// token budget is rejected before the parser walks it, even one the analyser would leave
// unanalysed, and the walk stops with the context's cause once ctx is done, or with
// dialectkit.ErrWalkBudget once the parser stops advancing. The analysis of a statement
// the dialect reads records its conflict action, which is ast.ConflictActionNone for any
// statement but an INSERT that handles conflicting rows.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the schema the query runs against. It
// tells the analyser which names are FTS5 tables, whose table-named column and
// table-valued form take a full-text query.
// Takes statement (ast.ParsedStatement) which is the parsed DML statement to analyse.
//
// Returns analysis (*ast.RawQueryAnalysis) which holds the analysed query structure.
// Returns err (error) when the statement is malformed or was parsed by another dialect,
// exceeds the token budget or the walk budget, the parser panics, the dialect was not
// built whole, or the context is cancelled, when it is the context's cause.
func (engine *Dialect) AnalyseQuery(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	statement ast.ParsedStatement,
) (analysis *ast.RawQueryAnalysis, err error) {
	defer func() { dialectkit.Recover(ctx, "sqlite: analyse query", recover(), &analysis, &err) }()

	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	parsed, ok := statement.Raw.(*parsedStatement)
	if !ok {
		return nil, fmt.Errorf("%w: %T", dialect.ErrForeignStatement, statement.Raw)
	}
	if engine.initError != nil {
		return nil, engine.initError
	}

	if int(parsed.kind) >= len(queryAnalysers) || queryAnalysers[parsed.kind] == nil {
		if parsed.overBudget {
			return nil, engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, min(len(parsed.tokens), engine.settings.Limits.TokensPerStatement()))
		}
		if start := dialectkit.CreateTableQueryStart(parsed.tokens, tokenIdentifier, tokenLeftParen, tokenRightParen, false); start > 0 {
			return engine.analyseTokens(ctx, catalogue, statement, parsed, parsed.tokens[start:], analyseCreateTableQuery)
		}
		return unanalysedStatement(parsed.tokens)
	}
	return engine.analyseTokens(ctx, catalogue, statement, parsed, parsed.tokens, queryAnalysers[parsed.kind])
}

// BuiltinFunctions returns the SQLite built-in function catalogue.
//
// Returns *ast.FunctionCatalogue which is the engine's function catalogue.
func (engine *Dialect) BuiltinFunctions() *ast.FunctionCatalogue {
	return engine.functions
}

// BuiltinTypes returns the SQLite built-in type catalogue.
//
// Returns *ast.TypeCatalogue which is the engine's type catalogue.
func (engine *Dialect) BuiltinTypes() *ast.TypeCatalogue {
	return engine.types
}

// NormaliseTypeName resolves a raw type name to a structured SQLType.
//
// When no modifiers are passed, a list of one or two numbers, each with an optional sign,
// written at the end of the name, as in decimal(10, 2) or varchar(255), is read as the
// type's modifiers, so the name resolves as a column declared with it does.
//
// Takes name (string) which is the raw type name as it appears in DDL.
// Takes modifiers (...int) which are optional precision or length modifiers.
//
// Returns sqlmodel.SQLType which is the normalised type using SQLite affinity rules.
func (engine *Dialect) NormaliseTypeName(name string, modifiers ...int) sqlmodel.SQLType {
	if len(modifiers) == 0 {
		if base, written, found := splitTypeModifiers(name); found {
			if result := engine.typeResolver.hooks.Resolve(strings.ToLower(strings.TrimSpace(name)), nil); result != nil {
				return *result
			}
			return engine.typeResolver.normalise(base, written...)
		}
	}
	return engine.typeResolver.normalise(name, modifiers...)
}

// TableValuedFunctionColumns returns the output column schema for a known table-valued
// function.
//
// Built-in table-valued functions, such as json_each and the pragma functions, the
// built-in schema tables the analyser reads as table-valued, such as sqlite_schema, and
// the result of a PRAGMA statement the dialect declares are resolved here. SQLite has no
// SQL-level CREATE FUNCTION, so the only table-valued sources a migration creates are
// FTS5 tables, which TableValuedFunctionFromCatalogue resolves.
//
// Takes functionName (string) which is the function name as it appears in the SQL source.
//
// Returns []ast.ScopedColumn which is the output schema, or nil when the function is not
// recognised.
func (*Dialect) TableValuedFunctionColumns(functionName string) []ast.ScopedColumn {
	lowered := strings.ToLower(functionName)
	columns, exists := tableValuedFunctionColumns[lowered]
	if !exists {
		columns, exists = pragmaResults[lowered]
	}
	if !exists {
		return nil
	}
	result := make([]ast.ScopedColumn, len(columns))
	copy(result, columns)
	return result
}

// TableValuedFunctionFromCatalogue resolves the table-valued form of an FTS5 table,
// `docs('query')`, which returns the table's matching rows.
//
// A panic during the lookup is recovered and returned as a dialectkit.PanicError, and its
// stack is logged once at Warn through the context's logger.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the FTS5 tables migrations created.
// Takes functionName (string) which is the table-valued function name.
//
// Returns result (dialect.TableFunctionResult) which has nil columns when the name does
// not identify an FTS5 table.
// Returns err (error) which is the cancellation cause or the recovered panic error.
func (*Dialect) TableValuedFunctionFromCatalogue(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	functionName string,
	_ dialect.FunctionOverloadSelector,
) (result dialect.TableFunctionResult, err error) {
	defer func() {
		dialectkit.Recover(ctx, "sqlite: table-valued function columns", recover(), &result, &err)
	}()

	if err := context.Cause(ctx); err != nil {
		return dialect.TableFunctionResult{}, err
	}
	return dialect.TableFunctionResult{Columns: fullTextTableColumns(catalogue, functionName), RowType: nil}, nil
}

// PromoteType consults the promote hooks, most recent first, and returns their first
// result.
//
// Without one, it prefers a REAL, then a NUMERIC, across numeric categories, takes a text
// type beside any type but a BLOB, since SQLite hands each row over in its own storage
// class and Go reads a number into a string but not text into a number, and otherwise
// keeps the left operand's type unchanged.
//
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is a hook's result, the winning number, the text type or
// the left operand's type.
func (engine *Dialect) PromoteType(left sqlmodel.SQLType, right sqlmodel.SQLType) sqlmodel.SQLType {
	return dialectkit.Promote(left, right, engine.promotion...)
}

// promotionLadder is SQLite's promotion after the hooks. It promotes to a REAL, then a
// NUMERIC, across numeric categories, and to a text type beside any type but a BLOB.
var promotionLadder = []dialectkit.PromotionStep{
	dialectkit.PromoteAcrossNumericCategories,
	textBesideAnyButBlob,
}

// textBesideAnyButBlob gives the right type where it is text and the left type is not a
// BLOB, since SQLite hands each row over in its own storage class and Go reads a number
// into a string but not text into a number.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the right type.
// Returns bool which is false unless the right type is text beside a type that is not a
// BLOB.
func textBesideAnyButBlob(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	return right, right.Category == sqlmodel.TypeCategoryText && left.Category != sqlmodel.TypeCategoryBinary
}

// CanImplicitCast reports whether SQLite allows implicit conversion between the given
// type categories.
//
// The cast hooks are consulted first, most recent first. Otherwise integers widen to
// decimals and reals, decimals to reals, and JSON and a UUID pass as text, because SQLite
// stores a JSON value and a UUID column's value as TEXT and its functions take them as
// such.
//
// Takes from (sqlmodel.SQLType) which is the source type.
// Takes to (sqlmodel.SQLType) which is the destination type.
//
// Returns bool which is true when implicit conversion is permitted.
func (engine *Dialect) CanImplicitCast(from sqlmodel.SQLType, to sqlmodel.SQLType) bool {
	allowed, answered := dialectkit.FirstHookAnswer(engine.settings.ImplicitCastHooks,
		func(hook func(from, to sqlmodel.SQLType) *bool) *bool { return hook(from, to) })
	if answered {
		return allowed
	}

	switch {
	case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryDecimal:
		return true
	case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryFloat:
		return true
	case from.Category == sqlmodel.TypeCategoryDecimal && to.Category == sqlmodel.TypeCategoryFloat:
		return true
	case from.Category == sqlmodel.TypeCategoryText && to.Category == sqlmodel.TypeCategoryText:
		return true
	case from.Category == sqlmodel.TypeCategoryJSON && to.Category == sqlmodel.TypeCategoryText:
		return true
	case from.Category == sqlmodel.TypeCategoryUUID && to.Category == sqlmodel.TypeCategoryText:
		return true
	default:
		return false
	}
}

// CoerceArgument reports SQLite function-argument conversion from blobs to text,
// supporting JSONB or JSON text stored as bytes. This conversion never returns NULL, and
// CanImplicitCast leaves blob and text values distinct elsewhere.
//
// Takes argument (dialect.CallArgument) which is the value the call passes.
// Takes parameter (sqlmodel.SQLType) which is the type the parameter declares.
//
// Returns dialect.ArgumentCoercion which says the conversion never gives NULL.
// Returns bool which is true for a blob argument to a text parameter.
func (*Dialect) CoerceArgument(argument dialect.CallArgument, parameter sqlmodel.SQLType) (dialect.ArgumentCoercion, bool) {
	coerced := argument.Type.Category == sqlmodel.TypeCategoryBinary && parameter.Category == sqlmodel.TypeCategoryText
	return dialect.ArgumentCoercion{MayBeNull: false, Untyped: false}, coerced
}

// CoreTypes returns SQLite's core types. These are BOOLEAN, TEXT, BIGINT for counts and
// the rowid, JSON, and INTEGER for a LIMIT or OFFSET parameter.
//
// Returns dialect.CoreTypes which holds the core types.
func (engine *Dialect) CoreTypes() dialect.CoreTypes {
	return engine.coreTypes()
}

// BinaryResult types the SQLite operators whose result differs from the common type of
// their operands. These are ||, the bit operators and the JSON arrows.
//
// Takes operator (string) which is the operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is false for an operator left to the structural default.
func (engine *Dialect) BinaryResult(operator string, left, _ sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	return engine.binaryResult(operator, left)
}

// UnaryResult types NOT and ~.
//
// Takes operator (string) which is the operator.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is false for an operator left to the structural default.
func (engine *Dialect) UnaryResult(operator string, _ sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	return engine.unaryResult(operator)
}

// analyseTokens walks a statement's tokens with one of the dialect's analysers.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the tables the statement reads.
// Takes statement (ast.ParsedStatement) which locates the statement in its source.
// Takes parsed (*parsedStatement) which is the classified statement.
// Takes tokens ([]token) which are the tokens to walk, the whole statement or the query
// it holds.
// Takes analyse (queryAnalyser) which analyses the tokens.
//
// Returns *ast.RawQueryAnalysis which describes the statement.
// Returns error when the statement exceeds the token budget or fails to parse.
func (engine *Dialect) analyseTokens(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	statement ast.ParsedStatement,
	parsed *parsedStatement,
	tokens []token,
	analyse queryAnalyser,
) (*ast.RawQueryAnalysis, error) {
	if budgetError := engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, min(len(parsed.tokens), engine.settings.Limits.TokensPerStatement())); budgetError != nil {
		return nil, budgetError
	}

	p := engine.newStatementParser(dialectkit.WalkGuard(ctx, len(tokens)), tokens, catalogue)
	p.spans = dialectkit.NewSpanRecorder(statement.Location)

	analysis, err := analyse(p)
	if err == nil {
		err = p.RequireStatementEnd(tokenSemicolon)
	}
	if p.syntaxError != nil {
		return nil, p.syntaxError
	}
	if err != nil {
		return nil, err
	}
	engine.recordStatementSpans(p, analysis, parsed, statement)
	analysis.Warnings = p.sortedWarnings()
	if len(*p.indexHints) > 0 && analysis.Detail == nil {
		analysis.Detail = &queryDetail{indexHints: slices.Clone(*p.indexHints)}
	}
	if analysis.ConflictAction == ast.ConflictActionUnrecorded {
		analysis.ConflictAction = ast.ConflictActionNone
	}
	return analysis, nil
}

// newStatementParser returns a parser over a statement's tokens, configured with the
// dialect's limits, type resolver and function catalogue. Its walk, and the walks of the
// parsers it starts for nested statements, share the interrupt, so the whole statement
// stops when it does.
//
// Takes interrupt (func() error) which stops the walk, as dialectkit.WalkGuard builds it
// for the statement.
// Takes tokens ([]token) which is the statement's token stream.
// Takes catalogue (*sqlmodel.Catalogue) which is the schema a query runs against, or nil
// for DDL.
//
// Returns *parser which is ready to walk the statement.
func (engine *Dialect) newStatementParser(interrupt func() error, tokens []token, catalogue *sqlmodel.Catalogue) *parser {
	p := newParser(tokens)
	p.Interrupt = interrupt
	p.maxParseDepth = engine.settings.Limits.ParseDepth()
	p.types = engine.typeResolver
	p.functions = engine.functions
	p.fullTextTables = fullTextTableNames(catalogue)
	if catalogue != nil {
		p.columnNames = newColumnNames(catalogue, tokens)
	}
	return p
}

// settings holds a SQLite dialect's name, its extra types and functions, the type-system
// hooks and the parser limits.
//
// Every option that registers something adds to what earlier options registered, so a
// flavour's own settings survive a caller's options of the same kind.
type settings struct {
	// Common holds the settings shared by base dialects.
	dialectkit.Common[*FunctionCatalogueBuilder]
}

// ddlHandler is a function that parses a DDL statement into a catalogue mutation.
type ddlHandler func(*parser, *Dialect) (*ast.SchemaChange, error)

// queryAnalyser is a function that analyses a DML statement.
type queryAnalyser func(*parser) (*ast.RawQueryAnalysis, error)

// analyseCreateTableQuery analyses the query of a CREATE TABLE ... AS statement, so the
// parameters it binds are typed as a SELECT's are.
//
// The statement returns no rows and writes the table it creates, so the analysis has no
// output columns and is not read-only.
//
// Takes p (*parser) which is positioned at the query.
//
// Returns *ast.RawQueryAnalysis which describes the query's parameters and reads.
// Returns error when the query fails to parse.
func analyseCreateTableQuery(p *parser) (*ast.RawQueryAnalysis, error) {
	analysis, err := p.analyseSelect()
	if analysis != nil {
		analysis.OutputColumns = nil
		analysis.ReadOnly = false
		p.spans.Discard()
	}
	return analysis, err
}

// unanalysedStatement returns an empty analysis for runnable SQLite statements that need
// no query analysis. It rejects unknown statement-opening words and parameters the
// generated code could not bind.
//
// Takes tokens ([]token) which are the statement's tokens.
//
// Returns *ast.RawQueryAnalysis which is empty for a runnable statement.
// Returns error which is a dialectkit.ParseError at the first token, or at the parameter,
// otherwise.
func unanalysedStatement(tokens []token) (*ast.RawQueryAnalysis, error) {
	if len(tokens) == 0 {
		return &ast.RawQueryAnalysis{}, nil
	}
	verb := tokens[0].Keyword(tokenIdentifier)
	if !runnableStatementWords[verb] {
		return nil, dialectkit.NewParseError(tokens[0], "expected a statement SQLite runs")
	}
	for _, candidate := range tokens {
		if isParameterToken(candidate.Kind) {
			return nil, dialectkit.UnboundParameterError(candidate, verb, "")
		}
	}
	return &ast.RawQueryAnalysis{}, nil
}
