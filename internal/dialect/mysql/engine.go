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
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/dialect/mysql/lexical"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

var (
	// ddlHandlers dispatches DDL statement kinds to their parser entry points.
	ddlHandlers = [statementKindCount]ddlHandler{
		statementKindCreateTable: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateTable(engine)
		},
		statementKindDropTable: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropTable() },
		statementKindAlterTable: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseAlterTable(engine)
		},
		statementKindCreateView:  func(p *parser, engine *Dialect) (*ast.SchemaChange, error) { return p.parseCreateView(engine.release) },
		statementKindDropView:    func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropView() },
		statementKindCreateIndex: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) { return p.parseCreateIndex(engine.release) },
		statementKindDropIndex:   func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropIndex() },
		statementKindCreateTrigger: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateOrDropTrigger(statementKindCreateTrigger)
		},
		statementKindDropTrigger: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateOrDropTrigger(statementKindDropTrigger)
		},
		statementKindCreateDatabase: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateDatabase()
		},
		statementKindDropDatabase: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropDatabase() },
		statementKindCreateFunction: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateFunction(engine)
		},
		statementKindDropFunction: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropFunction() },
		statementKindRenameTable:  func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseRenameTable() },
		statementKindCreateSequence: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateSequence()
		},
		statementKindDropSequence: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropSequence() },
	}

	// runOnRules names the words that open a statement, for finding a migration statement
	// that runs on into the next one because the semicolon between them is missing.
	runOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE: nil,
			"ALTER":       {keywordTABLE, "VIEW", keywordDATABASE, keywordSCHEMA, keywordFUNCTION, keywordPROCEDURE, "EVENT"},
			keywordDROP: {keywordTABLE, "VIEW", keywordDATABASE, keywordSCHEMA, keywordFUNCTION, keywordPROCEDURE, "TRIGGER",
				"EVENT", keywordINDEX, keywordSEQUENCE},
			"RENAME": {keywordTABLE},
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}

	// alterTableRunOnRules are runOnRules for an ALTER TABLE, whose actions open with ALTER
	// and DROP followed by an index, a key or a column, whose name may be any word.
	alterTableRunOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE: nil,
			"ALTER":       {keywordTABLE},
			keywordDROP:   {keywordTABLE},
			"RENAME":      {keywordTABLE},
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}

	// queryAnalysers dispatches DML statement kinds to their analysers. Kinds without an
	// entry use analyseUnanalysedStatement to check whether an empty analysis is allowed.
	queryAnalysers = [statementKindCount]queryAnalyser{
		statementKindSelect:  (*parser).analyseSelect,
		statementKindInsert:  dialectkit.ChangingRows(ast.DataChangeInsert, (*parser).analyseInsert),
		statementKindReplace: dialectkit.ChangingRows(ast.DataChangeInsert, (*parser).analyseInsert),
		statementKindUpdate:  dialectkit.ChangingRows(ast.DataChangeUpdate, (*parser).analyseUpdate),
		statementKindDelete:  dialectkit.ChangingRows(ast.DataChangeDelete, (*parser).analyseDelete),
		statementKindValues:  (*parser).analyseSelect,
		statementKindCall:    (*parser).analyseCall,
		statementKindShow:    (*parser).analyseShow,
	}
)

// Option configures a MySQL dialect.
//
// Options apply in the order given, and a flavour such as mariadb applies its own before
// the caller's. Every registering option is additive, as follows:
//   - extra types merge, a later entry replacing an earlier one of the same name.
//   - the built-ins WithoutBuiltinFunctions names accumulate and are left out first.
//   - extra-function registrations run in order after the built-in catalogue.
//   - the type, cast, promote and function-call hooks chain, the most recently added
//     consulted first, so a caller's hook can override a flavour's while a hook that
//     returns nil falls through to the earlier hooks and then to the built-in rules.
//
// WithName, WithReturning, the capability options and the limit options set a single
// value, the last one winning.
type Option func(*settings)

// Options constructs options for the common dialect settings.
var Options dialectkit.CommonOptions[*settings, *FunctionCatalogueBuilder, Option]

// Dialect is the MySQL implementation of dialect.DialectPort.
type Dialect struct {
	// functions is the MySQL function catalogue used for resolution.
	functions *ast.FunctionCatalogue

	// types is the MySQL type catalogue, holding the built-in types merged with any extra
	// types.
	types *ast.TypeCatalogue

	// typeResolver normalises type names through the hooks, the extra types and the built-in
	// types.
	typeResolver *typeResolver

	// initErr is the error building the dialect met, such as built-in signatures that did
	// not decode, which ApplyDDL and AnalyseQuery return. It is nil when it was built whole.
	initErr error

	// aliasKeywords lists the keywords the engine refuses as an output column's alias, built
	// once from the settings.
	aliasKeywords dialectkit.AliasKeywords

	// reservedNames lists the keywords the engine refuses as a table's or a column's name,
	// built once from the settings.
	reservedNames dialectkit.ReservedNames

	// promotion is the dialect's promotion ladder, the caller's hooks first, built once from
	// the settings.
	promotion []dialectkit.PromotionStep

	// settings captures dialect-level overrides for this engine instance.
	settings settings

	// serverVersion is the release of the server the engine reads SQL for, as the settings
	// resolve it.
	serverVersion dialect.ServerVersion

	// release is the MySQL release whose rules the engine follows, or the zero version for a
	// flavour that numbers its releases its own way.
	release dialect.ServerVersion
}

// ConcurrentQueryAnalysis reports whether separate statements can be analysed
// concurrently.
//
// Returns bool which reports whether separate queries may run concurrently.
func (engine *Dialect) ConcurrentQueryAnalysis() bool { return !engine.settings.SerialQueryHooks }

// New creates the MySQL dialect, named mysql and in the mysql family.
//
// Takes options (...Option) which configure the dialect's name, parser limits, types,
// functions, hooks and capabilities. See Option for how they combine.
//
// Returns *Dialect which is the configured dialect.
func New(options ...Option) *Dialect {
	configured := settings{}
	configured.Name = "mysql"
	configured.UngroupedColumns = dialect.UngroupedColumnsWarned
	configured.DroppedColumnIndexes = ast.ColumnIndexesTrim
	configured.SchemaRules = schemaRules{}
	configured.DDL = defaultDDLRules()
	configured.ServerVersions = dialect.BuiltinServerInfo(Family).Versions
	for _, option := range options {
		option(&configured)
	}
	return newDialect(&configured, builtinFunctionSpec)
}

// newDialect builds the dialect a configuration describes, keeping any error building it
// meets for ApplyDDL and AnalyseQuery to report.
//
// Takes configured (*settings) which is the configuration with every option applied.
// Takes loadSpec (func() (*dialectkit.FunctionSpec, error)) which gives the decoded
// built-in function signatures.
//
// Returns *Dialect which is the dialect.
func newDialect(configured *settings, loadSpec func() (*dialectkit.FunctionSpec, error)) *Dialect {
	serverVersion, versionErr := configured.ServerVersions.Resolve(configured.ServerVersion)
	if versionErr != nil {
		versionErr = fmt.Errorf("%s: %w", configured.Name, versionErr)
	}
	release := mySQLRelease(configured, serverVersion)
	types := buildTypeCatalogue(configured.ExtraTypes)
	functions, err := buildFunctionCatalogue(loadSpec, configured, types, serverVersion)
	if err != nil {
		err = fmt.Errorf("%s: building the dialect: %w", configured.Name, err)
	}
	aliasKeywords, reservedNames := mySQLKeywords(release)
	if configured.AliasRefusals != "" {
		aliasKeywords = dialectkit.NewAliasKeywords(configured.AliasRefusals, configured.AliasRefusals+" "+configured.BareAliasRefusals)
		reservedNames = dialectkit.NewReservedNames(configured.AliasRefusals, configured.AliasRefusals)
	}
	return &Dialect{
		settings:      *configured,
		types:         types,
		functions:     functions,
		typeResolver:  newTypeResolver(configured.TypeNormaliserHooks, configured.ExtraTypes).withRanges(configured.TypeModifierRanges),
		initErr:       errors.Join(versionErr, err),
		aliasKeywords: aliasKeywords,
		reservedNames: reservedNames,
		serverVersion: serverVersion,
		release:       release,
		promotion:     append([]dialectkit.PromotionStep{dialectkit.PromotionHooks(configured.PromoteTypeHooks)}, promotionLadder...),
	}
}

// Info describes the MySQL dialect, with question-mark parameters, no default schema, and
// the MySQL expression set, which excludes || string concatenation because MySQL treats
// || as logical OR.
//
// RETURNING is accepted on no statement unless WithReturning names some, as MariaDB does.
// The family is always mysql, so MariaDB and a custom WithName keep the MySQL type
// mappings and drivers. Each call returns a fresh copy, so a caller that changes one
// changes neither the dialect nor any other caller's copy.
//
// Returns dialect.Info which describes the dialect.
func (engine *Dialect) Info() dialect.Info {
	info := dialect.Info{
		NativeJSONSetting: "",
		Facts: dialect.Facts{
			Comments:         ast.DefaultSQLCommentStyle(),
			Lexical:          engine.settings.lexicalRules(),
			Name:             engine.settings.Name,
			Family:           Family,
			OperatorFeatures: engine.operatorFeatures(),
			Identifiers:      sqlmodel.IdentifierCase{Unquoted: sqlmodel.IdentifierFoldingNone, Insensitive: true},
			Placeholders:     placeholderForms,
			Returning:        engine.settings.Returning,
			IdentifierQuote:  dialect.IdentifierQuote{Open: "`", Close: "`"},
			Drivers:          []string{driverMySQL},
			ToJSON:           "",
			FloatBits:        dialect.FloatBitsSyntax{Single: "", Double: "", Arrow: ""},
			TextType:         "char",
			Filters:          dialect.FilterSyntax{Operators: nil, JSONPathFunctions: jsonPathFunctions, Casts: castForms, CastTypes: castTypes},
			Lists:            listSyntax,
			Pagination:       paginationSyntax,
			Ordering:         dialect.OrderingSyntax{NullsFirstAscending: true, NullsFirstDescending: false, NullsByIsNull: true, DistinctNullsDefaultOnly: false},
			MaxParameters:    maxParameters,
		},
		SchemaSearchPath:    []string{""},
		RowIDAliases:        nil,
		SystemColumns:       systemColumns,
		SelectAliases:       ast.ClauseGroupBy | ast.ClauseHaving | ast.ClauseOrderBy,
		SelectAliasOperands: ast.ClauseGroupBy | ast.ClauseHaving | ast.ClauseOrderBy,
		Expressions: (ast.SQLFeaturesBase &^ ast.SQLFeatureStringConcat) |
			ast.SQLFeatureWindowFunction |
			ast.SQLFeatureJSONOp |
			ast.SQLFeatureScalarSubquery |
			ast.SQLFeatureBitwiseOp,
		AsyncMutations:               false,
		ScalarFunctionsInFrom:        false,
		UngroupedColumns:             engine.settings.UngroupedColumns,
		ViewsFollowTheirTables:       false,
		ComputedTemporalAsText:       false,
		ColumnLists:                  dialect.ColumnListSyntax{ShortCTE: false, SurplusCTE: false, ShortDerived: false, NoDerivedLists: !engine.derivedColumnLists()},
		ViewsOnRename:                dialect.ViewsBreak,
		ViewsOnDrop:                  dialect.ViewsBreak,
		ServerVersion:                engine.serverVersion,
		ServerVersions:               engine.settings.ServerVersions,
		SchemaRules:                  engine.settings.SchemaRules,
		DDL:                          engine.settings.DDL,
		QueryTablesKeepNotNull:       true,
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

// ParseStatements tokenises and classifies SQL statements.
//
// A panic while tokenising or classifying is recovered and returned as a
// dialectkit.PanicError, and its stack is logged once at Warn through the context's
// logger. The context is checked before each statement is tokenised, and tokenising a
// statement stops at the dialect's token budget. A statement past it keeps only the
// tokens read so far, enough to classify it, and fails with an error wrapping
// dialectkit.ErrTokenBudget once it is applied or analysed, unless it is a statement
// ApplyDDL passes over.
//
// Takes sql (string) which is the SQL source to scan.
//
// Returns []ast.ParsedStatement which holds one entry per classified statement.
// Returns error when tokenisation fails, classifying panics, or the context is cancelled,
// giving the context's cause.
func (engine *Dialect) ParseStatements(ctx context.Context, sql string) (results []ast.ParsedStatement, err error) {
	defer func() { dialectkit.Recover(ctx, "mysql: parse statements", recover(), &results, &err) }()

	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	statements, err := lexStatements(ctx, engine.settings.lexicalRules(), sql, engine.settings.Limits.TokensPerStatement())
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
	Operation: "mysql: apply DDL",
	Ready: func(ctx context.Context, engine *Dialect) error {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		return engine.initErr
	},
	Handles: func(_ *Dialect, parsed *parsedStatement) bool {
		return int(parsed.kind) < len(ddlHandlers) && ddlHandlers[parsed.kind] != nil
	},
	Boundary: func(ctx context.Context, engine *Dialect, parsed *parsedStatement) error {
		window := dialectkit.TokenWindow[tokenKind]{Source: parsed.source, Tokens: parsed.tokens, Start: parsed.span.Start, End: parsed.span.End, Truncated: parsed.overBudget}
		return window.CheckRunOn(ctx, ddlBoundaryRules(parsed), tokenEOF, statementTokeniser(engine.settings.lexicalRules().Quotes.DoubleQuote))
	},
	Size: func(engine *Dialect, parsed *parsedStatement) error {
		return engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, min(len(parsed.tokens), engine.settings.Limits.TokensPerStatement()))
	},
	Parser: func(ctx context.Context, engine *Dialect, parsed *parsedStatement) (*parser, error) {
		if err := engine.rejectUnavailableSyntax(parsed.tokens); err != nil {
			return nil, err
		}
		return engine.newStatementParser(dialectkit.WalkGuard(ctx, len(parsed.tokens)), parsed), nil
	},
	Run: func(engine *Dialect, parsed *parsedStatement, p *parser) (*ast.SchemaChange, error) {
		return ddlHandlers[parsed.kind](p, engine)
	},
	End: func(p *parser, _ *parsedStatement) error {
		err := p.RequireStatementEnd(tokenSemicolon)
		if err != nil {
			p.recordSyntaxError(err)
		}
		return err
	},
	Syntax: func(p *parser) error { return p.syntaxError },
	After: func(_ *Dialect, parsed *parsedStatement, p *parser, m *ast.SchemaChange) (*ast.SchemaChange, error) {
		if err := unbalancedParenthesis(parsed.tokens); err != nil {
			return nil, err
		}
		if m != nil {
			m.Notes = append(m.Notes, p.notes...)
		}
		return m, nil
	},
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
	switch parsed.kind {
	case statementKindCreateFunction, statementKindCreateTrigger, statementKindUnknown:
		return nil
	default:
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
// statements exceeding the token budget fail before parsing. Statements without a DDL
// handler are exempt from the token budget. Routine and trigger bodies may contain
// unanalysed SQL.
//
// A parser or hook panic returns a dialectkit.PanicError and logs its stack once at Warn.
//
// Takes statement (ast.ParsedStatement) which is the DDL statement to apply.
//
// Returns *ast.SchemaChange which describes the catalogue change, or nil when the
// statement kind produces no mutation.
// Returns error when the statement was parsed by another dialect (wrapping
// dialect.ErrForeignStatement), is malformed, the context is cancelled, the token budget
// is exceeded, the walk stops advancing, or the parser panics.
func (engine *Dialect) ApplyDDL(
	ctx context.Context,
	_ dialect.DDLTypeLookup, statement ast.ParsedStatement,
) (mutation *ast.SchemaChange, err error) {
	return dialectkit.ApplyDDL(ctx, engine, statement, &ddlProtocol)
}

// AnalyseQuery performs structural analysis of a DML statement for the MySQL dialect.
//
// The analysis must consume the whole statement. Tokens left after a complete statement
// fail it with a dialectkit.ParseError naming the first of them, and so does a
// parenthesis never closed or closing nothing, so nothing is silently dropped. Syntax
// errors, including expressions nested past the depth cap, are returned as ordinary
// errors so the analyser reports them as diagnostics. A panic, in the analyser or in a
// hook, is recovered and returned as a dialectkit.PanicError, and its stack is logged
// once at Warn through the context's logger. A statement over the token budget, even one
// with nothing to analyse, is rejected before the parser walks it, and the walk stops
// once the context is done or the parser stops advancing, so a single statement cannot
// drive the analyser into a very long walk. A statement the engine runs that holds
// nothing to analyse, such as SET or TRUNCATE, yields an empty analysis, and one opening
// with a word that starts no statement is rejected with a dialectkit.ParseError. The
// analysis of a statement the dialect reads records its conflict action, which is
// ast.ConflictActionNone for any statement but an INSERT or REPLACE that handles
// conflicting rows.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the table an INSERT that lists no
// columns writes, or is nil.
// Takes statement (ast.ParsedStatement) which is the DML statement to analyse.
//
// Returns *ast.RawQueryAnalysis which holds the structural analysis result.
// Returns error when the statement was parsed by another dialect (wrapping
// dialect.ErrForeignStatement), is malformed or over budget, the walk stops advancing,
// analysis panics, or the context is cancelled.
func (engine *Dialect) AnalyseQuery(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	statement ast.ParsedStatement,
) (analysis *ast.RawQueryAnalysis, err error) {
	defer func() { dialectkit.Recover(ctx, "mysql: analyse query", recover(), &analysis, &err) }()

	if cause := context.Cause(ctx); cause != nil {
		return nil, cause
	}
	parsed, ok := statement.Raw.(*parsedStatement)
	if !ok {
		return nil, fmt.Errorf("%w: %T", dialect.ErrForeignStatement, statement.Raw)
	}
	if engine.initErr != nil {
		return nil, engine.initErr
	}

	if parsed.overBudget {
		return nil, engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, min(len(parsed.tokens), engine.settings.Limits.TokensPerStatement()))
	}
	analyse, queryStart := statementAnalyser(parsed)
	if analyse == nil {
		return analyseUnanalysedStatement(parsed)
	}
	if budgetError := engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, min(len(parsed.tokens), engine.settings.Limits.TokensPerStatement())); budgetError != nil {
		return nil, budgetError
	}
	if syntaxError := engine.rejectUnavailableSyntax(parsed.tokens); syntaxError != nil {
		return nil, syntaxError
	}

	p := engine.newStatementParser(dialectkit.WalkGuard(ctx, len(parsed.tokens)), parsed)
	p.spans = dialectkit.NewSpanRecorder(statement.Location)
	p.catalogue = catalogue
	p.Position = queryStart

	analysis, err = analyse(p)
	if err == nil {
		err = p.requireEnd()
	}
	if p.syntaxError != nil {
		return nil, p.syntaxError
	}
	if err != nil {
		return nil, err
	}
	if balanceError := unbalancedParenthesis(parsed.tokens); balanceError != nil {
		return nil, balanceError
	}
	engine.recordStatementSpans(p, analysis, parsed, statement)
	analysis.Warnings = p.sortedWarnings()
	if analysis.ConflictAction == ast.ConflictActionUnrecorded {
		analysis.ConflictAction = ast.ConflictActionNone
	}
	return analysis, nil
}

// BuiltinFunctions returns the MySQL built-in function catalogue.
//
// Returns *ast.FunctionCatalogue which lists the engine's resolved function definitions.
func (engine *Dialect) BuiltinFunctions() *ast.FunctionCatalogue {
	return engine.functions
}

// BuiltinTypes returns the MySQL built-in type catalogue.
//
// Returns *ast.TypeCatalogue which lists the engine's resolved type definitions.
func (engine *Dialect) BuiltinTypes() *ast.TypeCatalogue {
	return engine.types
}

// NormaliseTypeName resolves a raw type name to a structured SQLType.
//
// When no modifiers are passed, a list of one or two numbers written at the end of the
// name, as in decimal(10,2) or varchar(20), is read as the type's modifiers.
//
// Takes name (string) which is the raw type name from the SQL source.
// Takes modifiers (...int) which carry optional precision and scale modifiers parsed from
// the type expression.
//
// Returns sqlmodel.SQLType which describes the normalised type.
func (engine *Dialect) NormaliseTypeName(name string, modifiers ...int) sqlmodel.SQLType {
	if len(modifiers) == 0 {
		return engine.typeResolver.normaliseWritten(name)
	}
	return engine.typeResolver.normalise(name, modifiers...)
}

// TableValuedFunctionColumns returns output columns for a known TVF, or for the result of
// a SHOW statement the dialect declares, which its analysis reads as one.
//
// Takes functionName (string) which is the table-valued function name.
//
// Returns []ast.ScopedColumn which lists output columns, or nil when the function is not
// recognised.
func (engine *Dialect) TableValuedFunctionColumns(functionName string) []ast.ScopedColumn {
	if shown, isShow := showResults[functionName]; isShow {
		result := make([]ast.ScopedColumn, 0, len(shown))
		for _, column := range shown {
			result = append(result, ast.ScopedColumn{
				Origin:   sqlmodel.ColumnOrigin{},
				Name:     column.name,
				SQLType:  engine.NormaliseTypeName(column.typeName),
				Nullable: column.nullable,
			})
		}
		return result
	}
	columns, exists := tableValuedFunctionColumns[functionName]
	if !exists {
		return nil
	}
	result := make([]ast.ScopedColumn, len(columns))
	copy(result, columns)
	return result
}

// TableValuedFunctionFromCatalogue resolves set-returning UDFs.
//
// Looks up the function signature and return type in the catalogue to recover column
// definitions for composite or set-of return types. An unqualified name is looked up
// through the schemas on the catalogue's search path, in order, and a name qualified as
// schema.name in that schema alone, so the first schema on the path that defines the
// function decides its columns. Missing catalogue entries are passed over. A panic is
// recovered and returned as a dialectkit.PanicError, and its stack is logged once at Warn
// through the context's logger.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the schema catalogue to search. A nil
// result gives no columns.
// Takes functionName (string) which is the table-valued function name, bare or qualified
// by its schema.
//
// Returns result (dialect.TableFunctionResult) which holds the resolved fields and any
// declared row type.
// Returns error which is non-nil only when the lookup panics.
func (*Dialect) TableValuedFunctionFromCatalogue(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	functionName string,
	_ dialect.FunctionOverloadSelector,
) (result dialect.TableFunctionResult, err error) {
	defer func() {
		dialectkit.Recover(ctx, "mysql: table-valued function columns", recover(), &result, &err)
	}()

	schemaName, bareName := splitQualifiedFunctionName(functionName)
	for schema, signatures := range catalogue.FunctionsOnPath(schemaName, bareName) {
		for _, signature := range signatures {
			if signature == nil || !signature.ReturnsSet {
				continue
			}
			if resolved := resolveCompositeColumns(catalogue, schema, signature.ReturnType); resolved != nil {
				return dialect.TableFunctionResult{Columns: resolved, RowType: nil}, nil
			}
		}
	}
	return dialect.TableFunctionResult{}, nil
}

// PromoteType consults promotion hooks, then widens integer or float types within the
// same category, and across numeric categories prefers a float, then a decimal. Other
// pairs keep the left type.
//
// Takes left (sqlmodel.SQLType) which is the left operand type.
// Takes right (sqlmodel.SQLType) which is the right operand type.
//
// Returns sqlmodel.SQLType which is the promoted type for the pair.
func (engine *Dialect) PromoteType(left sqlmodel.SQLType, right sqlmodel.SQLType) sqlmodel.SQLType {
	return dialectkit.Promote(left, right, engine.promotion...)
}

// CanImplicitCast reports whether MySQL permits an implicit type conversion.
//
// It includes conversions used by function arguments while preserving MySQL's rules for
// mixed-type expressions. A truth value is the integer 0 or 1, so it converts to any
// number.
//
// Takes from (sqlmodel.SQLType) which is the source type.
// Takes to (sqlmodel.SQLType) which is the destination type.
//
// Returns bool which is true when MySQL allows the implicit conversion.
func (engine *Dialect) CanImplicitCast(
	from sqlmodel.SQLType,
	to sqlmodel.SQLType,
) bool {
	if allowed, answered := dialectkit.FirstHookAnswer(engine.settings.ImplicitCastHooks,
		func(hook func(from, to sqlmodel.SQLType) *bool) *bool { return hook(from, to) }); answered {
		return allowed
	}

	switch {
	case from.Category == sqlmodel.TypeCategoryBoolean && isNumericCategory(to.Category):
		return true
	case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryFloat:
		return true
	case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryDecimal:
		return true
	case from.Category == sqlmodel.TypeCategoryFloat && to.Category == sqlmodel.TypeCategoryDecimal:
		return true
	case from.Category == sqlmodel.TypeCategoryDecimal && to.Category == sqlmodel.TypeCategoryFloat:
		return true
	case to.Category == sqlmodel.TypeCategoryText && convertsToString(from.Category):
		return true
	case from.Category == sqlmodel.TypeCategoryText && to.Category == sqlmodel.TypeCategoryJSON:
		return true
	default:
		return false
	}
}

// CoerceArgument recognises MySQL's date and time function-argument conversions.
//
// Invalid date values can produce NULL, so these conversions may make the result
// nullable.
//
// Takes argument (dialect.CallArgument) which is the value the call passes. MySQL
// converts a computed value as it does a literal.
// Takes parameter (sqlmodel.SQLType) which is the type the function's parameter declares.
//
// Returns dialect.ArgumentCoercion which says the call may be NULL.
// Returns bool which is true when MySQL converts the argument.
func (*Dialect) CoerceArgument(argument dialect.CallArgument, parameter sqlmodel.SQLType) (dialect.ArgumentCoercion, bool) {
	if parameter.Category != sqlmodel.TypeCategoryTemporal {
		return dialect.ArgumentCoercion{}, false
	}
	switch argument.Type.Category {
	case sqlmodel.TypeCategoryText, sqlmodel.TypeCategoryInteger, sqlmodel.TypeCategoryDecimal, sqlmodel.TypeCategoryFloat:
		return dialect.ArgumentCoercion{MayBeNull: true, Untyped: false}, true
	default:
		return dialect.ArgumentCoercion{}, false
	}
}

// CoreTypes returns MySQL's core types. These are BOOLEAN, TEXT, BIGINT for counts, JSON
// and INT for a LIMIT or OFFSET parameter, with no implicit row identifier.
//
// Returns dialect.CoreTypes which holds the core types.
func (engine *Dialect) CoreTypes() dialect.CoreTypes {
	return engine.coreTypes()
}

// BinaryResult types the MySQL operators whose result differs from the common type of
// their operands. These are + and - of an INTERVAL, - between two temporal values, /,
// DIV, the bit operators and the JSON arrows.
//
// Takes operator (string) which is the operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is false for an operator left to the structural default.
func (engine *Dialect) BinaryResult(operator string, left, right sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	return engine.binaryResult(operator, left, right)
}

// UnaryResult types Boolean, bitwise and integer negation operators.
//
// Takes operator (string) which is the operator.
// Takes operand (sqlmodel.SQLType) which is the operand's type.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is false for an operator left to the structural default.
func (engine *Dialect) UnaryResult(operator string, operand sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	return engine.unaryResult(operator, operand)
}

// ResolveFunctionCall resolves a function call using MySQL overload rules.
//
// Only registered signatures with a matching argument count are considered. Custom
// function-call hooks run first. A panic, in a hook or in resolution, is recovered and
// returned as a dialectkit.PanicError, and its stack is logged once at Warn through the
// context's logger.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the schema catalogue to search.
// Takes name (string) which is the function name to resolve.
// Takes schema (string) which scopes the lookup, or empty for any schema.
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the actual argument types
// provided at the call site.
//
// Returns *ast.FunctionResolution which describes the chosen signature, or nil when no
// overload matches or the catalogue does not register the function.
// Returns error when resolution fails or panics.
func (engine *Dialect) ResolveFunctionCall(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	name string,
	schema string,
	argumentTypes []sqlmodel.SQLType,
) (resolution *ast.FunctionResolution, err error) {
	defer func() { dialectkit.Recover(ctx, "mysql: resolve function call", recover(), &resolution, &err) }()

	lowered := strings.ToLower(name)
	if engine.functions == nil || !slices.ContainsFunc(engine.functions.Functions[lowered], takesArguments(len(argumentTypes))) {
		return nil, nil
	}
	return engine.resolveBuiltinCall(catalogue, lowered, schema, argumentTypes)
}

// resolveBuiltinCall types a call of a built-in function through the function-call hooks,
// then through the MySQL resolver for the release.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the schema catalogue, or nil.
// Takes lowered (string) which is the lower-cased function name.
// Takes schema (string) which scopes the lookup, or empty for any schema.
// Takes argumentTypes ([]sqlmodel.SQLType) which carries the call's argument types.
//
// Returns *ast.FunctionResolution which describes the call, or nil when no rule types it.
// Returns error when resolution fails.
func (engine *Dialect) resolveBuiltinCall(
	catalogue *sqlmodel.Catalogue,
	lowered string,
	schema string,
	argumentTypes []sqlmodel.SQLType,
) (*ast.FunctionResolution, error) {
	if hooked, answered := dialectkit.FirstHookAnswer(engine.settings.FunctionCallHooks,
		func(hook func(name string, argumentTypes []sqlmodel.SQLType) *ast.FunctionResolution) *ast.FunctionResolution {
			return hook(lowered, argumentTypes)
		}); answered {
		return &hooked, nil
	}
	result, err := newFunctionResolver(engine.release).ResolveFunctionCall(catalogue, lowered, schema, argumentTypes)
	if result != nil && schema == "" && !engine.settings.BindParametersAtExecution {
		result.PrepareWith(engine.functionPreparation(lowered))
	}
	return result, err
}

// operatorFeatures returns the operators the dialect has and the expression feature each
// needs, leaving out the -> and ->> JSON operators when the engine lacks them, so neither
// the analyser nor the runtime query builder offers them.
//
// Returns map[string]ast.ExpressionFeature which maps each operator to its feature.
func (engine *Dialect) operatorFeatures() map[string]ast.ExpressionFeature {
	if !engine.settings.JSONArrowsUnavailable {
		return operatorFeatures
	}
	features := maps.Clone(operatorFeatures)
	delete(features, operatorJSONExtract)
	delete(features, operatorJSONUnquote)
	return features
}

// newStatementParser returns a parser over a statement's tokens, configured with the
// dialect's limits, types and capabilities. Its walk, and the walks of the parsers it
// starts for nested constructs, which share the interrupt and so one budget for the whole
// statement, stop when the interrupt returns an error.
//
// Takes interrupt (func() error) which is the statement's dialectkit.WalkGuard.
// Takes parsed (*parsedStatement) which is the classified statement.
//
// Returns *parser which is ready to walk the statement.
func (engine *Dialect) newStatementParser(interrupt func() error, parsed *parsedStatement) *parser {
	p := newParser(parsed.tokens)
	p.Flavour = engine.settings.Flavour
	p.Interrupt = interrupt
	p.source = parsed.source
	p.maxParseDepth = engine.settings.Limits.ParseDepth()
	p.types = engine.typeResolver
	p.functions = engine.functions
	p.noDerivedColumnLists = !engine.derivedColumnLists()
	p.aliasKeywords = engine.aliasKeywords
	p.reservedNames = engine.reservedNames
	p.inlineReferencesIgnored = beforeMySQL9(engine.release)
	p.tableReferencesNeedColumns = beforeMySQL9(engine.release)
	return p
}

// rejectUnavailableSyntax reports syntax disabled or unsupported by the selected engine.
//
// The first offending token is reported, preventing SQL that the server would reject.
//
// Takes tokens ([]token) which is the statement's token stream.
//
// Returns error which is a dialectkit.ParseError at the first unavailable token, or nil.
func (engine *Dialect) rejectUnavailableSyntax(tokens []token) error {
	for _, current := range tokens {
		switch {
		case current.Kind == tokenLeftBracket || current.Kind == tokenRightBracket:
			return dialectkit.NewParseError(current, "MySQL has no array subscript or bracket syntax")
		case engine.settings.JSONArrowsUnavailable && (current.Kind == tokenArrow || current.Kind == tokenDoubleArrow):
			return dialectkit.NewParseError(current, "the "+current.Value+" JSON operator is not available in this dialect; "+
				"use JSON_EXTRACT, or JSON_UNQUOTE(JSON_EXTRACT(...)) for ->>")
		}
	}
	return nil
}

// settings holds configuration for a MySQL variant. Flavours such as MariaDB add their
// own name, functions, types, hooks and capabilities to it through the options, without
// forking the parser.
//
// Every option that registers something adds to what earlier options registered, so a
// flavour's own settings survive a caller's options of the same kind.
type settings struct {
	// SchemaRules is how the engine names unnamed constraints and indexes. It is MySQL's
	// unless WithSchemaRules sets it.
	SchemaRules dialect.SchemaRules

	// BareAliasRefusals lists the keywords the engine refuses as an alias written straight
	// after a select item, replacing MySQL's when set.
	BareAliasRefusals string

	// AliasRefusals lists the keywords the engine refuses as an alias, after AS or not,
	// replacing MySQL's when set.
	AliasRefusals string

	// FunctionCallHooks holds the ResolveFunctionCall hooks in registration order. The most
	// recently added hook is consulted first.
	FunctionCallHooks []func(name string, argumentTypes []sqlmodel.SQLType) *ast.FunctionResolution

	// FlavourFunctionSpec loads a flavour's signatures, after the withheld MySQL functions
	// are removed and before caller-supplied extra functions are added.
	FlavourFunctionSpec func() (*dialectkit.FunctionSpec, error)

	// WithheldFunctions holds the lower-cased names of the built-in functions left out of
	// the catalogue, before any extra function registers. Each WithoutBuiltinFunctions adds
	// to it.
	WithheldFunctions []string

	// DDL lists how the engine applies DDL to its schema. It is MySQL's as WithDDLRules
	// changes it.
	DDL dialect.DDLRules

	// Common holds the settings shared by base dialects.
	dialectkit.Common[*FunctionCatalogueBuilder]

	// DerivedColumnListsFrom is the first server release that takes a column list after a
	// derived table's alias. The zero version means every release takes one.
	DerivedColumnListsFrom dialect.ServerVersion

	// TypeModifierRanges holds the limits on type modifiers where the flavour differs from
	// MySQL.
	TypeModifierRanges TypeModifierRanges

	// Flavour holds the base grammar and type differences of a derived dialect.
	Flavour

	// Returning is the set of statements that accept a RETURNING clause. It is empty unless
	// WithReturning sets it.
	Returning ast.DataChange

	// UngroupedColumns is how the engine treats a column read outside every aggregate of a
	// query that aggregates without GROUP BY. MySQL's default mode, with ONLY_FULL_GROUP_BY,
	// rejects the query, so it is dialect.UngroupedColumnsWarned unless WithUngroupedColumns
	// sets it.
	UngroupedColumns dialect.UngroupedColumnRule

	// ANSIQuotes records that the server's sql_mode holds ANSI_QUOTES, which reads "..." as
	// a quoted identifier rather than a string.
	ANSIQuotes bool

	// FlavourVersions records that a flavour, such as MariaDB, numbers its releases its own
	// way, so MySQL's release rules, such as the functions MySQL 9 removed, do not apply.
	FlavourVersions bool

	// DroppedColumnIndexes selects the index dependency rule for column removal.
	DroppedColumnIndexes ast.ColumnIndexPolicy
}

// WithSchemaRules names the constraints and indexes a migration leaves unnamed as a
// flavour does, such as MariaDB.
//
// Takes rules (dialect.SchemaRules) which is the flavour's naming.
//
// Returns Option which applies the naming.
func WithSchemaRules(rules dialect.SchemaRules) Option {
	return func(configured *settings) {
		configured.SchemaRules = rules
	}
}

// WithDDLRules changes how the dialect says its engine applies DDL, starting from MySQL's
// rules.
//
// Takes change (func(*dialect.DDLRules)) which sets the flavour's rules.
//
// Returns Option which applies the change.
func WithDDLRules(change func(*dialect.DDLRules)) Option {
	return func(configured *settings) {
		change(&configured.DDL)
	}
}

// WithDroppedColumnIndexes configures index dependencies when a column is removed.
//
// Takes policy (ast.ColumnIndexPolicy) which selects the dialect's dependency rule.
//
// Returns Option which replaces the default MySQL rule.
func WithDroppedColumnIndexes(policy ast.ColumnIndexPolicy) Option {
	return func(configured *settings) {
		configured.DroppedColumnIndexes = policy
	}
}

// lexicalRules returns the engine's lexical rules for its SQL mode. Under them "..." is a
// string unless the mode holds ANSI_QUOTES.
//
// Returns sqllex.Rules which describes the engine.
func (d *settings) lexicalRules() sqllex.Rules {
	if d.ANSIQuotes {
		return lexical.ANSIQuotesRules()
	}
	return lexical.Rules()
}

// ddlHandler is a function that parses a DDL statement into a catalogue mutation.
type ddlHandler func(*parser, *Dialect) (*ast.SchemaChange, error)

// queryAnalyser is a function that analyses a DML statement.
type queryAnalyser func(*parser) (*ast.RawQueryAnalysis, error)

// WithFlavourFunctionSpec registers the flavour's signatures after MySQL's and before any
// custom extra functions. The builder resolves their types against the configured type
// catalogue.
//
// Takes load (func() (*dialectkit.FunctionSpec, error)) which decodes the signatures.
//
// Returns Option which installs the flavour's function specification.
func WithFlavourFunctionSpec(load func() (*dialectkit.FunctionSpec, error)) Option {
	return func(configured *settings) {
		configured.FlavourFunctionSpec = load
	}
}

// WithoutBuiltinFunctions removes all overloads of the named built-in functions.
//
// Names match without regard to case, and repeated calls accumulate. Extra functions are
// registered afterwards, allowing replacement signatures.
//
// Takes names (...string) which name the built-in functions to leave out.
//
// Returns Option which leaves them out.
func WithoutBuiltinFunctions(names ...string) Option {
	return func(configured *settings) {
		for _, name := range names {
			configured.WithheldFunctions = append(configured.WithheldFunctions, strings.ToLower(name))
		}
	}
}

// WithFunctionCallHook adds a hook for resolving built-in function results.
//
// Hooks run newest first for registered signatures with matching argument counts. The
// first non-nil result takes precedence over built-in rules.
//
// Takes hook (func(name string, argumentTypes []sqlmodel.SQLType)
// *ast.FunctionResolution) which receives the lower-cased function name and the call's
// argument types, each marked nullable when the argument may be NULL, and returns the
// resolution, or nil to decline.
//
// Returns Option which adds the hook.
func WithFunctionCallHook(hook func(name string, argumentTypes []sqlmodel.SQLType) *ast.FunctionResolution) Option {
	return func(configured *settings) {
		if hook != nil {
			configured.SerialQueryHooks = true
			configured.FunctionCallHooks = append(configured.FunctionCallHooks, hook)
		}
	}
}

// WithReturning sets the statements that accept a RETURNING clause, replacing any set
// before. MySQL accepts it on none, which is the default, and a flavour that accepts it
// on some, as MariaDB does on INSERT and DELETE, names them.
//
// Takes statements (ast.DataChange) which is the set of statements, or zero for none.
//
// Returns Option which installs the set on a dialect.
func WithReturning(statements ast.DataChange) Option {
	return func(configured *settings) {
		configured.Returning = statements
	}
}

// WithUngroupedColumns sets how the engine treats a column a query reads outside every
// aggregate when the query aggregates without GROUP BY, as dialect.Info.UngroupedColumns
// describes.
//
// MySQL rejects such a query in its default mode, whose sql_mode holds
// ONLY_FULL_GROUP_BY, and returns one row otherwise, so the default is
// dialect.UngroupedColumnsWarned. A flavour whose default mode accepts the query, such as
// MariaDB, sets dialect.UngroupedColumnsNullable.
//
// Takes rule (dialect.UngroupedColumnRule) which is how the engine treats the column.
//
// Returns Option which applies the rule.
func WithUngroupedColumns(rule dialect.UngroupedColumnRule) Option {
	return func(configured *settings) {
		configured.UngroupedColumns = rule
	}
}

// WithANSIQuotes sets whether the server runs with ANSI_QUOTES in its sql_mode.
//
// MySQL's and MariaDB's default mode reads "..." as a string, as in CONCAT(a, ":", b), so
// the dialect does too unless this option turns ANSI_QUOTES on, which reads "..." as a
// quoted identifier, as standard SQL does.
//
// Takes enabled (bool) which records whether the mode holds ANSI_QUOTES.
//
// Returns Option which applies the mode.
func WithANSIQuotes(enabled bool) Option {
	return func(configured *settings) {
		configured.ANSIQuotes = enabled
	}
}

// WithDerivedColumnListsFrom sets the first server release that takes a column list after
// a derived table's alias, as in FROM (SELECT ...) AS d (a, b). Every MySQL release does,
// and MariaDB does from 11.8.
//
// Takes release (dialect.ServerVersion) which is the first release that takes the form.
//
// Returns Option which applies the capability.
func WithDerivedColumnListsFrom(release dialect.ServerVersion) Option {
	return func(configured *settings) {
		configured.DerivedColumnListsFrom = release
	}
}

// WithAliasRefusals sets the keywords the engine refuses, unquoted, as an output column's
// alias, in place of MySQL's.
//
// Takes reserved (string) which lists, separated by spaces, the keywords refused after AS
// or not.
// Takes bare (string) which lists the further keywords refused only straight after a
// select item.
//
// Returns Option which applies the lists.
func WithAliasRefusals(reserved, bare string) Option {
	return func(configured *settings) {
		configured.AliasRefusals = reserved
		configured.BareAliasRefusals = bare
	}
}

// splitQualifiedFunctionName splits a function name qualified as schema.name into its
// schema and its bare name.
//
// Takes functionName (string) which is the bare or qualified name.
//
// Returns schema (string) which is the schema, or empty for a bare name.
// Returns name (string) which is the bare name.
func splitQualifiedFunctionName(functionName string) (schema string, name string) {
	before, after, qualified := strings.Cut(functionName, ".")
	if !qualified {
		return "", functionName
	}
	return before, after
}

// resolveCompositeColumns expands a composite return type into columns.
//
// Takes catalogue (*sqlmodel.Catalogue) which carries the schemas to consult for
// composite type lookups.
// Takes declaringSchema (*sqlmodel.Schema) which is the schema declaring the calling
// function.
// Takes returnType (sqlmodel.SQLType) which is the composite return type to expand.
//
// Returns []ast.ScopedColumn which lists one entry per composite field, or nil when the
// type is not a known composite or a catalogue entry it needs is missing.
func resolveCompositeColumns(
	catalogue *sqlmodel.Catalogue,
	declaringSchema *sqlmodel.Schema,
	returnType sqlmodel.SQLType,
) []ast.ScopedColumn {
	if returnType.EngineName == "" || declaringSchema == nil {
		return nil
	}

	schema := declaringSchema
	if returnType.Schema != "" && returnType.Schema != declaringSchema.Name {
		if targetSchema := catalogue.Schemas[returnType.Schema]; targetSchema != nil {
			schema = targetSchema
		}
	}

	compositeType := schema.CompositeTypes[returnType.EngineName]
	if compositeType == nil {
		return nil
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

// convertsToString reports whether MySQL converts a value of a category to a string where
// a string is expected, which it does for a string, a number, or a date and time.
//
// Takes category (sqlmodel.SQLTypeCategory) which is the value's category.
//
// Returns bool which is true when the value converts.
func convertsToString(category sqlmodel.SQLTypeCategory) bool {
	switch category {
	case sqlmodel.TypeCategoryText, sqlmodel.TypeCategoryInteger, sqlmodel.TypeCategoryDecimal,
		sqlmodel.TypeCategoryFloat, sqlmodel.TypeCategoryTemporal:
		return true
	default:
		return false
	}
}

// takesArguments returns a test of whether an overload takes a number of arguments.
//
// Takes count (int) which is the number of arguments a call passes.
//
// Returns func(*sqlmodel.Function) bool which reports whether an overload takes them.
func takesArguments(count int) func(*sqlmodel.Function) bool {
	return func(overload *sqlmodel.Function) bool {
		return count >= overload.RequiredArguments() && (overload.IsVariadic || count <= len(overload.Arguments))
	}
}

// booleanAsInteger returns a BOOLEAN as the TINYINT MySQL stores it as, so it promotes
// with integers as the server promotes it, and any other type as it is.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
//
// Returns sqlmodel.SQLType which is the type to promote.
func booleanAsInteger(sqlType sqlmodel.SQLType) sqlmodel.SQLType {
	if sqlType.Category != sqlmodel.TypeCategoryBoolean {
		return sqlType
	}
	return sqlmodel.NewIntegerType("tinyint", widthTinyint, false)
}

// mixedCategoryType returns the type MySQL gives a column whose values are of two
// categories that are not both numbers. It is a binary string when either is one, the
// text one when either is text, and a VARCHAR otherwise, as a DATE and an INT meet as
// text.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the common type.
func mixedCategoryType(left, right sqlmodel.SQLType) sqlmodel.SQLType {
	for _, category := range []sqlmodel.SQLTypeCategory{sqlmodel.TypeCategoryBinary, sqlmodel.TypeCategoryText} {
		if left.Category == category {
			return left
		}
		if right.Category == category {
			return right
		}
	}
	return sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar")
}

// promotionLadder is the type MySQL and MariaDB give a column, a CASE or a function such
// as IF or GREATEST whose values are of two types, after the hooks.
//
// A side of unknown type, such as a bare NULL, takes the other's type, as the servers
// type SELECT id, score ... UNION ALL SELECT id, NULL ... with score's BIGINT. Two
// booleans stay boolean. Otherwise a boolean is the TINYINT MySQL stores it as, a float
// then a decimal wins across numeric categories, a pair of other categories meets as
// mixedCategoryType says, a signed and an unsigned integer meet in the narrowest signed
// integer holding both, and integers and floats give the wider.
var promotionLadder = []dialectkit.PromotionStep{
	dialectkit.UnknownGivesWay,
	bothBooleans,
	dialectkit.Converting(booleanAsInteger,
		dialectkit.PromoteAcrossNumericCategories,
		mixedCategories,
		dialectkit.IntegersBy(integerLadder),
		dialectkit.WiderWithin(sqlmodel.TypeCategoryFloat),
	),
}

// integerLadder lists MySQL's signed integers a signed and an unsigned integer can meet
// in, and the DECIMAL a BIGINT UNSIGNED meets any signed integer in.
var integerLadder = dialectkit.IntegerLadder{
	Beyond: func() sqlmodel.SQLType { return sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "decimal") },
	Signed: []dialectkit.IntegerRung{
		{Name: "smallint", Width: widthSmallint},
		{Name: "mediumint", Width: widthMediumint},
		{Name: "int", Width: widthInt},
		{Name: "bigint", Width: widthBigint},
	},
}

// bothBooleans keeps the left type of two booleans, which MySQL keeps boolean.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the left type.
// Returns bool which is false unless both are booleans.
func bothBooleans(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	return left, left.Category == sqlmodel.TypeCategoryBoolean && right.Category == sqlmodel.TypeCategoryBoolean
}

// mixedCategories gives the type two values of different categories meet in, as
// mixedCategoryType says.
//
// Takes left (sqlmodel.SQLType) which is the first type.
// Takes right (sqlmodel.SQLType) which is the second type.
//
// Returns sqlmodel.SQLType which is the common type.
// Returns bool which is false for a pair of one category.
func mixedCategories(left, right sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	if left.Category == right.Category {
		return sqlmodel.SQLType{}, false
	}
	return mixedCategoryType(left, right), true
}

// analyseCreateTableQuery analyses the query of a CREATE TABLE ... SELECT statement, so
// the parameters the query binds are typed as a SELECT's are.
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

// statementAnalyser picks the analyser for a statement, which for CREATE TABLE ... SELECT
// is the analyser of the query that fills the table.
//
// Takes parsed (*parsedStatement) which is the statement.
//
// Returns queryAnalyser which analyses the statement, or nil when the statement has
// nothing to analyse.
// Returns int which indexes the token the walk starts at.
func statementAnalyser(parsed *parsedStatement) (queryAnalyser, int) {
	if int(parsed.kind) < len(queryAnalysers) && queryAnalysers[parsed.kind] != nil {
		return queryAnalysers[parsed.kind], 0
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

// createTableQueryStart finds the query a CREATE TABLE statement fills its table from,
// which may follow the table with no AS.
//
// Takes tokens ([]token) which are the statement's tokens.
//
// Returns int which indexes the query's first token, or 0 when the table is not filled
// from a query.
func createTableQueryStart(tokens []token) int {
	start := dialectkit.CreateTableQueryStart(tokens, tokenIdentifier, tokenLeftParen, tokenRightParen, true)
	if start < 0 {
		return 0
	}
	first := tokens[start]
	if first.Kind == tokenLeftParen || startsQuery(first) {
		return start
	}
	return 0
}
