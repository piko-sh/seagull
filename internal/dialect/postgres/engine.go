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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/dialect/postgres/lexical"
	"seagull.sh/seagull/internal/dialect/postgres/pgext"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

// bareSelectAliases lists the clauses where PostgreSQL reads a select-list alias only as
// a whole item, taking ORDER BY total but not ORDER BY total + 1.
const bareSelectAliases = ast.ClauseGroupBy | ast.ClauseOrderBy

var (
	// createTableQueryWords lists the words that open the query of a CREATE TABLE ... AS.
	createTableQueryWords = []string{keywordSELECT, keywordWITH, keywordVALUES, keywordTABLE}

	// statementAnalysers dispatches each DML statement kind to the parser routine that
	// analyses it.
	statementAnalysers = [statementKindCount]func(*parser) (*ast.RawQueryAnalysis, error){
		statementKindSelect: (*parser).analyseSelect,
		statementKindInsert: dialectkit.ChangingRows(ast.DataChangeInsert, (*parser).analyseInsert),
		statementKindUpdate: dialectkit.ChangingRows(ast.DataChangeUpdate, (*parser).analyseUpdate),
		statementKindDelete: dialectkit.ChangingRows(ast.DataChangeDelete, (*parser).analyseDelete),
		statementKindValues: (*parser).analyseSelect,
		statementKindCall:   (*parser).analyseCall,
	}

	// ddlHandlers dispatches each DDL statement kind to the parser routine that produces the
	// corresponding catalogue mutation.
	ddlHandlers = [statementKindCount]ddlHandler{
		statementKindCreateTable: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateTable(engine)
		},
		statementKindDropTable: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropTable() },
		statementKindAlterTable: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseAlterTable(engine)
		},
		statementKindCreateView: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseCreateView() },
		statementKindDropView:   func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropView() },
		statementKindAlterView:  func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseAlterView() },
		statementKindCreateIndex: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateIndex()
		},
		statementKindDropIndex: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropIndex() },
		statementKindCreateTrigger: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateOrDropTrigger(statementKindCreateTrigger)
		},
		statementKindDropTrigger: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateOrDropTrigger(statementKindDropTrigger)
		},
		statementKindCreateType: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateType(engine)
		},
		statementKindAlterType: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseAlterType() },
		statementKindDropType:  func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropType() },
		statementKindCreateFunction: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateFunction(engine)
		},
		statementKindDropFunction: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseDropFunction(engine)
		},
		statementKindCreateSchema: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateSchema()
		},
		statementKindDropSchema: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) { return p.parseDropSchema() },
		statementKindCreateExtension: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateExtension()
		},
		statementKindDropExtension: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseDropExtension()
		},
		statementKindCreateSequence: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseCreateSequence()
		},
		statementKindDropSequence: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseDropSequence()
		},
		statementKindComment: func(p *parser, engine *Dialect) (*ast.SchemaChange, error) {
			return p.parseComment(engine.settings.DDL.ProtectedCatalogTypeArray)
		},
		statementKindSetSearchPath: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseSearchPath()
		},
		statementKindAlterSequence: func(p *parser, _ *Dialect) (*ast.SchemaChange, error) {
			return p.parseAlterSequence()
		},
	}
)

var (
	// runOnRules names the words that open a DDL statement, for finding a statement that
	// runs on into the next one because the semicolon between them is missing.
	runOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE: append(slices.Clone(runOnObjects), "INDEX", "TRIGGER", "UNIQUE", "OR", "TEMP", "TEMPORARY",
				"UNLOGGED", "GLOBAL", "LOCAL", keywordFOREIGN, "RECURSIVE", "RULE", "POLICY", "AGGREGATE", "CAST",
				"CONSTRAINT", "EVENT", "OPERATOR", "COLLATION", "STATISTICS", "PUBLICATION", "SUBSCRIPTION", "SERVER",
				"ROLE", "USER", "DATABASE", "TABLESPACE", "TEXT", "LANGUAGE"),
			"COMMENT":   {keywordON},
			"ALTER":     runOnObjects,
			keywordDROP: append(slices.Clone(runOnObjects), "INDEX", "TRIGGER"),
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}

	// alterTableRunOnRules are runOnRules for an ALTER TABLE, whose actions open with ALTER
	// and DROP followed by a column name, which may be a word such as type.
	alterTableRunOnRules = dialectkit.RunOnRules[tokenKind]{
		Starters: map[string][]string{
			keywordCREATE: {keywordTABLE, "VIEW", "MATERIALIZED", "INDEX", "UNIQUE", keywordTYPE, "SEQUENCE", "OR",
				"FUNCTION", "TRIGGER"},
			"COMMENT":   {keywordON},
			"ALTER":     {keywordTABLE},
			keywordDROP: {keywordTABLE},
		},
		Word:  tokenIdentifier,
		Open:  tokenLeftParen,
		Close: tokenRightParen,
	}

	// runOnObjects names the objects an ALTER or DROP statement opens with.
	runOnObjects = []string{keywordTABLE, "VIEW", "MATERIALIZED", keywordTYPE, "DOMAIN", "SEQUENCE", keywordSCHEMA,
		"FUNCTION", "PROCEDURE", "EXTENSION"}
)

// Option configures a PostgreSQL dialect.
//
// Options apply in the order given, and a flavour such as cockroachdb applies its own
// before the caller's. Every registering option is additive, as follows:
//   - extra types merge, a later entry replacing an earlier one of the same name.
//   - extra-function registrations run in order after the built-in catalogue.
//   - statement extensions and post-parse hooks are consulted in order.
//   - the type, cast and promote hooks chain, the most recently added consulted first, so
//     a caller's hook can override a flavour's while a hook that returns nil falls
//     through to the earlier hooks and then to the built-in rules.
//
// WithName, WithLexicalRules and the limit options set a single value, the last one
// winning.
type Option func(*settings)

// Options constructs options for the common dialect settings.
var Options dialectkit.CommonOptions[*settings, *FunctionCatalogueBuilder, Option]

// Dialect is the PostgreSQL implementation of dialect.DialectPort.
type Dialect struct {
	// initErr is the error building the dialect met, such as built-in signatures that did
	// not decode, which ApplyDDL and AnalyseQuery return, or nil when it was built whole.
	initErr error

	// aliasKeywords lists the keywords the engine refuses as an output column's alias, built
	// once from the settings so each statement's parser shares it.
	aliasKeywords dialectkit.AliasKeywords

	// reservedNames lists the keywords the engine refuses as a table's or a column's name,
	// built once from the settings so each statement's parser shares it.
	reservedNames dialectkit.ReservedNames

	// typeResolver normalises type names through the hooks, the extra types and the built-in
	// types.
	typeResolver *typeResolver

	// accessors maps each accessor type, by lower-cased name, to the names of the functions
	// that return it, when the dialect was built WithAccessorArrows. It is nil otherwise.
	accessors map[string][]string

	// withheldFunctions holds the lower-cased names of the built-in functions the dialect
	// leaves out, which ResolveFunctionCall never resolves.
	withheldFunctions map[string]struct{}

	// tokenise reads one statement's tokens under the dialect's comment rules. Tests swap it
	// to count the work lexStatements does.
	tokenise dialectkit.StatementTokeniser[tokenKind]

	// types holds the built-in PostgreSQL type catalogue plus any extra definitions supplied
	// via the dialect options.
	types *ast.TypeCatalogue

	// functions holds the built-in PostgreSQL function catalogue plus any extra signatures
	// supplied via the dialect options.
	functions *ast.FunctionCatalogue

	// promotion is the dialect's promotion ladder, the caller's hooks first, built once from
	// the settings.
	promotion []dialectkit.PromotionStep

	// settings stores the active dialect configuration and override hooks.
	settings settings

	// info is the description Info hands out copies of, built once from the settings so the
	// parser can read it without copying it for every statement.
	info dialect.Info

	// serverVersion is the release of the server the engine reads SQL for, as the settings
	// resolve it.
	serverVersion dialect.ServerVersion
}

// ConcurrentQueryAnalysis reports whether separate statements can be analysed
// concurrently.
//
// Returns bool which reports whether separate queries may run concurrently.
func (engine *Dialect) ConcurrentQueryAnalysis() bool { return !engine.settings.SerialQueryHooks }

// New creates the PostgreSQL dialect, named postgres and in the postgres family.
//
// Takes options (...Option) which configure the dialect's name, parser limits, types,
// functions and hooks. See Option for how they combine.
//
// Returns *Dialect which is the configured dialect.
//
// A built-in function catalogue that did not decode whole, or a problem an extra function
// registration reported, does not stop the dialect being built, because every ApplyDDL
// and AnalyseQuery returns it instead.
func New(options ...Option) *Dialect {
	configured := settings{}
	configured.Name = "postgres"
	configured.LexicalRules = lexical.Rules()
	configured.SchemaRules = schemaRules{}
	configured.DDL = defaultDDLRules()
	configured.ServerVersions = dialect.BuiltinServerInfo(Family).Versions
	configured.Ordering = dialect.OrderingSyntax{NullsFirstAscending: false, NullsFirstDescending: true, NullsByIsNull: false, DistinctNullsDefaultOnly: false}
	configured.SystemColumns = systemColumns
	for _, option := range options {
		option(&configured)
	}
	return newDialect(&configured, builtinFunctionSpec)
}

// newDialect builds the dialect New describes from its configured settings and the
// built-in function signatures loadSpecification gives.
//
// Takes configured (*settings) which is the dialect's configuration, copied into the
// dialect.
// Takes loadSpecification (func() (*dialectkit.FunctionSpec, error)) which gives the
// decoded built-in function signatures.
//
// Returns *Dialect which is the dialect.
func newDialect(configured *settings, loadSpecification func() (*dialectkit.FunctionSpec, error)) *Dialect {
	withheld := make(map[string]struct{}, len(configured.WithheldFunctions))
	for _, name := range configured.WithheldFunctions {
		withheld[name] = struct{}{}
	}
	serverVersion, versionErr := configured.ServerVersions.Resolve(configured.ServerVersion)
	if versionErr != nil {
		versionErr = fmt.Errorf("%s: %w", configured.Name, versionErr)
	} else if configured.ddlForVersion != nil {
		configured.ddlForVersion(&configured.DDL, serverVersion)
	}
	types := buildTypeCatalogue(configured.ExtraTypes)
	functions, err := buildFunctionCatalogue(loadSpecification, configured.ExtraFunctions, withheld, types)
	if err != nil {
		err = fmt.Errorf("%s: building the dialect: %w", configured.Name, err)
	}
	var accessors map[string][]string
	if len(configured.AccessorTypes) > 0 {
		accessors = accessorFunctions(functions, configured.AccessorTypes)
	}
	engine := &Dialect{
		settings:          *configured,
		types:             types,
		functions:         functions,
		typeResolver:      newTypeResolver(configured.TypeNormaliserHooks, configured.ExtraTypes),
		accessors:         accessors,
		withheldFunctions: withheld,
		initErr:           errors.Join(versionErr, err),
		reservedNames:     postgresReservedNames,
		aliasKeywords:     postgresAliasKeywords,
		info:              dialect.Info{},
		serverVersion:     serverVersion,
		tokenise:          statementTokeniser(configured.LexicalRules.Comments, !configured.CockroachDBClauses),
		promotion:         append([]dialectkit.PromotionStep{dialectkit.PromotionHooks(configured.PromoteTypeHooks)}, promotionLadder...),
	}
	if configured.ReservedColumns != "" || configured.ReservedTables != "" {
		engine.reservedNames = dialectkit.NewReservedNames(configured.ReservedColumns, configured.ReservedTables)
	}
	if configured.BareAliasRefusals != "" {
		engine.aliasKeywords = dialectkit.NewAliasKeywords("", configured.BareAliasRefusals)
	}
	engine.info = engine.describe()
	return engine
}

// Info describes the PostgreSQL dialect, with dollar-numbered parameters, the public
// default schema, RETURNING support and the PostgreSQL expression set.
//
// Its lexical rules are PostgreSQL's unless WithLexicalRules replaced them. The family is
// always postgres, so flavours built on this dialect, and a custom WithName, keep the
// postgres type mappings and drivers. Each call returns a copy the caller owns, and
// changing its slices or maps changes neither the dialect nor another caller's copy.
//
// Returns dialect.Info which describes the dialect.
func (engine *Dialect) Info() dialect.Info {
	return engine.info.Clone()
}

// ParseStatements splits, tokenises and classifies SQL statements for the PostgreSQL
// dialect.
//
// The dialect's lexical rules (PostgreSQL's unless WithLexicalRules replaced them) decide
// where each statement begins and ends. Each statement is then tokenised in place, so
// Location and Length are the byte span of the statement's first to last significant
// token in sql. A statement is tokenised no further than the per-statement token budget,
// so a huge statement costs no more memory than the budget allows, and ApplyDDL and
// AnalyseQuery refuse such a statement when they would walk it. Registered
// StatementExtensions may override the built-in classification so child engines can claim
// their own statement shapes, and each is handed its own copy of the statement's tokens.
// The context is checked before each statement is tokenised and classified. A panic, in
// the dialect or in an extension's Classify, is recovered and returned as a
// dialectkit.PanicError, and its stack is logged once at Warn through the context's
// logger.
//
// Takes sql (string) which is the source SQL to split, tokenise and classify.
//
// Returns results ([]ast.ParsedStatement) which holds one entry per parsed statement.
// Returns err (error) when the SQL leaves a string, comment or procedural block
// unterminated, tokenising a statement fails, classifying panics, or the context is done,
// which gives the context's cause.
func (engine *Dialect) ParseStatements(ctx context.Context, sql string) (results []ast.ParsedStatement, err error) {
	defer func() { dialectkit.Recover(ctx, "postgres: parse statements", recover(), &results, &err) }()

	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	statements, err := engine.lexStatements(ctx, sql)
	if err != nil {
		return nil, err
	}

	results = make([]ast.ParsedStatement, 0, len(statements))
	for _, statement := range statements {
		if err := context.Cause(ctx); err != nil {
			return nil, err
		}
		results = append(results, ast.ParsedStatement{
			Raw:      engine.classify(sql, statement),
			Location: statement.Span.Start,
			Length:   statement.Span.End - statement.Span.Start,
		})
	}

	return results, nil
}

// ddlContext supplies the read-only schema preceding a replayed statement. A standalone
// parse has only the dialect's configured type information.
type ddlContext struct {
	// engine is the dialect that parses and applies the statement.
	engine *Dialect

	// types looks up types created earlier in the replay, or is nil for a standalone parse.
	types dialect.DDLTypeLookup
}

// ddlProtocol selects the native DDL grammar and preserves this family's error order.
var ddlProtocol = dialectkit.Protocol[ddlContext, *parsedStatement, *parser]{
	Operation: "postgres: apply DDL",
	Ready: func(ctx context.Context, ddl ddlContext) error {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		return ddl.engine.initErr
	},
	Handles: func(ddl ddlContext, parsed *parsedStatement) bool { return ddl.engine.hasDDLHandler(parsed) },
	Boundary: func(ctx context.Context, ddl ddlContext, parsed *parsedStatement) error {
		window := dialectkit.TokenWindow[tokenKind]{Source: parsed.source, Tokens: parsed.tokens, Start: parsed.start, End: parsed.end, Truncated: parsed.overBudget}
		return window.CheckRunOn(ctx, ddlBoundaryRules(parsed), tokenEOF, ddl.engine.tokenise)
	},
	Size: func(ddl ddlContext, parsed *parsedStatement) error {
		return ddl.engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, len(parsed.tokens))
	},
	Parser: func(ctx context.Context, ddl ddlContext, parsed *parsedStatement) (*parser, error) {
		cursor := ddl.engine.newStatementParser(dialectkit.WalkGuard(ctx, len(parsed.tokens)), parsed)
		cursor.ddlTypes = ddl.types
		return cursor, nil
	},
	Run: func(ddl ddlContext, parsed *parsedStatement, p *parser) (*ast.SchemaChange, error) {
		m, _, err := ddl.engine.dispatchDDL(p, parsed)
		return m, err
	},
	End: func(p *parser, _ *parsedStatement) error {
		return p.recordSyntaxError(p.RequireStatementEnd(tokenSemicolon))
	},
	Syntax: func(p *parser) error { return p.syntax.err },
	After: func(ddl ddlContext, parsed *parsedStatement, p *parser, change *ast.SchemaChange) (*ast.SchemaChange, error) {
		return ddl.engine.finishDDL(parsed, p, change)
	},
	Unhandled: func(ctx context.Context, ddl ddlContext, parsed *parsedStatement) (*ast.SchemaChange, error) {
		p := ddl.engine.newStatementParser(dialectkit.WalkGuard(ctx, len(parsed.tokens)), parsed)
		if err := p.syntax.err; err != nil {
			return nil, err
		}
		return ddl.engine.finishDDL(parsed, p, nil)
	},
	Failed: nil,
	Checks: [2]dialectkit.DDLCheck{dialectkit.CheckSize, dialectkit.CheckBoundary},
}

// ddlBoundaryRules selects the missing-separator grammar for a parsed statement.
//
// Takes parsed (*parsedStatement) which supplies the native kind and retained tokens.
//
// Returns *dialectkit.RunOnRules[tokenKind] which is nil for a grammar that owns its
// body.
func ddlBoundaryRules(parsed *parsedStatement) *dialectkit.RunOnRules[tokenKind] {
	if parsed.kind == statementKindCreateFunction || parsed.kind == statementKindCreateSchema {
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
// statements exceeding the token budget fail before parsing. UnanalysedParts records
// unsupported parts, including view bodies beyond the depth limit.
//
// A parser or hook panic returns a dialectkit.PanicError and logs its stack once at Warn.
//
// Takes types (dialect.DDLTypeLookup) which supplies the type identities the replayed
// migrations have created so far.
// Takes statement (ast.ParsedStatement) which is the DDL statement to apply.
//
// Returns mutation (*ast.SchemaChange) which describes the catalogue change.
// Returns err (error) which is non-nil when the statement was parsed by another dialect
// (wrapping dialect.ErrForeignStatement), is malformed, a hook fails, the parser panics,
// or the context is cancelled.
func (engine *Dialect) ApplyDDL(
	ctx context.Context,
	types dialect.DDLTypeLookup, statement ast.ParsedStatement,
) (mutation *ast.SchemaChange, err error) {
	return dialectkit.ApplyDDL(ctx, ddlContext{engine: engine, types: types}, statement, &ddlProtocol)
}

// AnalyseQuery performs structural analysis of a DML statement for the PostgreSQL
// dialect.
//
// The analysis must consume the whole statement. Tokens left after a complete statement
// fail it with a dialectkit.ParseError naming the first of them, so nothing is silently
// dropped. A statement with no analysing routine is analysed as empty only when it opens
// with a word that starts a statement holding nothing to analyse, such as SET or
// TRUNCATE, and otherwise fails with a dialectkit.ParseError. A malformed statement is
// reported as a returned syntax error. A panic in the analyser or a hook is recovered and
// returned as a dialectkit.PanicError, and its stack is logged once at Warn through the
// context's logger. A statement over the per-statement token budget is rejected before
// the parser walks it, and the walk stops with the context's cause once the context is
// done.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the schema the query runs against, which
// tells what a user-defined function called in a FROM clause returns, where nil holds
// none.
// Takes statement (ast.ParsedStatement) which is the DML statement to analyse.
//
// Returns analysis (*ast.RawQueryAnalysis) which describes the query structure.
// Returns err (error) which is non-nil when the statement was parsed by another dialect
// (wrapping dialect.ErrForeignStatement), is malformed or over budget, analysis panics,
// or the context is cancelled.
func (engine *Dialect) AnalyseQuery(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	statement ast.ParsedStatement,
) (analysis *ast.RawQueryAnalysis, err error) {
	defer func() { dialectkit.Recover(ctx, "postgres: analyse query", recover(), &analysis, &err) }()

	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	parsed, ok := statement.Raw.(*parsedStatement)
	if !ok {
		return nil, fmt.Errorf("%w: %T", dialect.ErrForeignStatement, statement.Raw)
	}
	if engine.initErr != nil {
		return nil, engine.initErr
	}

	analyser, parsed, queryStart := statementAnalyser(parsed)
	if analyser == nil {
		if err := engine.unanalysedStatementError(parsed); err != nil {
			return nil, err
		}
		return &ast.RawQueryAnalysis{}, nil
	}
	if budgetErr := engine.settings.Limits.CheckWindow(len(parsed.tokens), parsed.overBudget, len(parsed.tokens)); budgetErr != nil {
		return nil, budgetErr
	}

	statementParser := engine.newStatementParser(dialectkit.WalkGuard(ctx, len(parsed.tokens)), parsed)
	statementParser.catalogue = catalogue
	statementParser.spans = dialectkit.NewSpanRecorder(statement.Location)
	statementParser.Position = queryStart

	analysis, err = analyser(statementParser)
	if err == nil {
		err = statementParser.requireEnd()
	}
	hints := indexHintMarkers(parsed.tokens, statementParser.CockroachDBClauses)
	if statementParser.syntax.err != nil {
		return nil, explainForeignPlaceholder(statementParser.syntax.err, parsed.tokens, hints)
	}
	if err != nil {
		return nil, explainForeignPlaceholder(err, parsed.tokens, hints)
	}
	if statementParser.syntax.unmodelled != nil {
		return nil, statementParser.syntax.unmodelled
	}
	if len(*statementParser.indexHints) > 0 && analysis.Detail == nil {
		analysis.Detail = &queryDetail{indexHints: slices.Clone(*statementParser.indexHints)}
	}
	warnings := statementWarnings{kept: analysis.Warnings, leftOut: 0}
	foreignPlaceholderWarnings(parsed.tokens, hints, &warnings)
	untypedParameterWarnings(analysis, statementParser.untypedPlaces(), parsed.tokens, &warnings)
	analysis.Warnings = warnings.finish()
	engine.recordStatementSpans(statementParser, analysis, parsed, statement)
	return analysis, nil
}

// analyseCreateTableQuery analyses the query of a CREATE TABLE ... AS statement, so the
// parameters the query binds are typed as a SELECT's are.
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

// BuiltinFunctions returns the PostgreSQL built-in function catalogue.
//
// Returns *ast.FunctionCatalogue which lists every registered function signature.
func (engine *Dialect) BuiltinFunctions() *ast.FunctionCatalogue {
	return engine.functions
}

// BuiltinTypes returns the PostgreSQL built-in type catalogue.
//
// Returns *ast.TypeCatalogue which lists every registered type.
func (engine *Dialect) BuiltinTypes() *ast.TypeCatalogue {
	return engine.types
}

// NormaliseTypeName resolves a raw type name to a structured SQLType.
//
// A name matches a built-in or extra type whatever its letter case, and an unknown name
// is folded to lower case, as an unquoted identifier is. When no modifiers are passed, a
// name written with a double-quoted word or a modifier list is read as a column type is.
// "Shapes"."Pair" names the type Pair in the schema Shapes, keeping their letters, a
// quoted word names a built-in or extra type only when written in lower case, so "Point"
// is not point, and numeric(10,2) has precision 10 and scale 2.
//
// Takes name (string) which is the raw type name from the SQL source.
// Takes modifiers (...int) which carry optional precision or length values.
//
// Returns sqlmodel.SQLType which describes the resolved type.
func (engine *Dialect) NormaliseTypeName(name string, modifiers ...int) sqlmodel.SQLType {
	return engine.typeResolver.normalise(name, modifiers...)
}

// TableValuedFunctionColumns returns output columns for a known function. They are a
// built-in table-valued function's, or else those its set-returning signatures in the
// dialect's function catalogue agree on, extra functions included, such as a flavour's.
//
// Takes functionName (string) which is the table-valued function name.
//
// Returns []ast.ScopedColumn which lists the output columns, or nil when the function is
// not known.
func (engine *Dialect) TableValuedFunctionColumns(functionName string) []ast.ScopedColumn {
	return builtinTableFunctionColumns(engine.functions, functionName)
}

// TableValuedFunctionFromCatalogue resolves user-defined functions returning composite,
// set-of, or inline RETURNS TABLE column lists by looking up the function signature in
// the catalogue.
//
// The functionName may be a bare identifier, found through the catalogue's search path in
// order, as PostgreSQL resolves it, or a schema-qualified "schema.name" reference, found
// in that schema alone.
//
// A panic is recovered and returned as a dialectkit.PanicError, and its stack is logged
// once at Warn through the context's logger.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the registered function signatures.
// Takes functionName (string) which is the bare or schema-qualified function name.
// Takes selectOverload (dialect.FunctionOverloadSelector) which selects the routine
// overload for the supplied argument types.
//
// Returns result (dialect.TableFunctionResult) which holds the resolved fields and any
// declared row type.
// Returns err (error) which is non-nil only when the lookup panics.
func (*Dialect) TableValuedFunctionFromCatalogue(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	functionName string,
	selectOverload dialect.FunctionOverloadSelector,
) (result dialect.TableFunctionResult, err error) {
	defer func() {
		dialectkit.Recover(ctx, "postgres: table-valued function columns", recover(), &result, &err)
	}()

	return catalogueTableFunctionResult(catalogue, functionName, selectOverload), nil
}

// PromoteType consults registered hooks, then returns the wider type within the same
// category, comparing the widths of integers and of floats. Across numeric categories it
// prefers a float, then a decimal.
//
// Takes left (sqlmodel.SQLType) which is the first candidate type.
// Takes right (sqlmodel.SQLType) which is the second candidate type.
//
// Returns sqlmodel.SQLType which is the first hook result, the wider of the two when both
// share a numeric category, the winning number across categories, otherwise left.
func (engine *Dialect) PromoteType(left sqlmodel.SQLType, right sqlmodel.SQLType) sqlmodel.SQLType {
	return dialectkit.Promote(left, right, engine.promotion...)
}

// promotionLadder is PostgreSQL's promotion after the hooks, which gives a float, then a
// decimal, across numeric categories, the left type across any other categories, and the
// wider integer or float within one.
var promotionLadder = []dialectkit.PromotionStep{
	dialectkit.PromoteAcrossNumericCategories,
	dialectkit.KeepLeftAcrossCategories,
	dialectkit.WiderWithin(sqlmodel.TypeCategoryInteger, sqlmodel.TypeCategoryFloat),
}

// CanImplicitCast reports whether PostgreSQL allows an implicit conversion. A decimal
// converts to a float implicitly, but a float converts to a decimal only by assignment.
//
// Takes from (sqlmodel.SQLType) which is the source type.
// Takes to (sqlmodel.SQLType) which is the destination type.
//
// Returns bool which is true when the conversion is permitted.
func (engine *Dialect) CanImplicitCast(
	from sqlmodel.SQLType,
	to sqlmodel.SQLType,
) bool {
	allowed, answered := dialectkit.FirstHookAnswer(engine.settings.ImplicitCastHooks,
		func(hook func(from, to sqlmodel.SQLType) *bool) *bool { return hook(from, to) })
	if answered {
		return allowed
	}

	switch {
	case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryFloat:
		return true
	case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryDecimal:
		return true
	case from.Category == sqlmodel.TypeCategoryDecimal && to.Category == sqlmodel.TypeCategoryFloat:
		return true
	case from.Category == sqlmodel.TypeCategoryText && to.Category == sqlmodel.TypeCategoryText:
		return true
	default:
		return false
	}
}

// RefusesArgument reports whether the engine refuses a function argument its parameter's
// category or CanImplicitCast would accept.
//
// PostgreSQL passes a smallint to an integer parameter but refuses a bigint, and passes a
// real to a double precision parameter but refuses the reverse. A dialect with
// Flavour.ImplicitNarrowing passes both. A dialect with Flavour.StrictNumericArguments
// refuses an integer for a float or decimal parameter and a decimal for a float one, as
// CockroachDB does, unless the argument is a constant, which it types from the parameter.
//
// Takes argument (dialect.CallArgument) which is the value the call passes.
// Takes parameter (sqlmodel.SQLType) which is the parameter's declared type.
//
// Returns bool which is true when the engine refuses the argument.
func (engine *Dialect) RefusesArgument(argument dialect.CallArgument, parameter sqlmodel.SQLType) bool {
	from, to := argument.Type, parameter
	if engine.settings.StrictNumericArguments && !argument.Constant {
		switch {
		case from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryFloat,
			from.Category == sqlmodel.TypeCategoryInteger && to.Category == sqlmodel.TypeCategoryDecimal,
			from.Category == sqlmodel.TypeCategoryDecimal && to.Category == sqlmodel.TypeCategoryFloat:
			return true
		}
	}
	if engine.settings.ImplicitNarrowing || from.Category != to.Category {
		return false
	}
	fromRank, fromRanked := narrowingRanks[strings.ToLower(from.EngineName)]
	toRank, toRanked := narrowingRanks[strings.ToLower(to.EngineName)]
	return fromRanked && toRanked && fromRank > toRank
}

// narrowingRanks orders the integer and floating-point types by width, so a type passes
// to a parameter of an equal or higher rank of its category.
var narrowingRanks = map[string]int{
	"int2":   1,
	"int4":   2,
	"int8":   3,
	"float4": 1,
	"float8": 2,
}

// CoerceArgument recognises PostgreSQL function-argument conversions beyond
// CanImplicitCast. A quoted literal is read as the parameter's type, which never makes
// the result nullable.
//
// Takes argument (dialect.CallArgument) which is the value the call passes.
//
// Returns dialect.ArgumentCoercion which says the conversion never gives NULL.
// Returns bool which is true when PostgreSQL converts the argument.
func (*Dialect) CoerceArgument(argument dialect.CallArgument, _ sqlmodel.SQLType) (dialect.ArgumentCoercion, bool) {
	switch {
	case argument.Literal && argument.Type.Category == sqlmodel.TypeCategoryText:
		return dialect.ArgumentCoercion{MayBeNull: false, Untyped: false}, true
	default:
		return dialect.ArgumentCoercion{}, false
	}
}

// UntypedArgumentType chooses the type PostgreSQL gives an argument of unknown type among
// the types the fitting overloads declare at its position. A string type wins when any
// overload takes one, and otherwise float8, the preferred numeric type, wins for a
// placeholder such as abs($1) whose overloads all take numbers.
//
// Takes candidates ([]sqlmodel.SQLType) which holds the overloads' declared types.
//
// Returns sqlmodel.SQLType which is the chosen type.
// Returns bool which is false when PostgreSQL would find the call ambiguous, as for
// numbers none of which is float8, or types of different categories none of which is a
// string. It is always false when parameters are typed from their context, as CockroachDB
// refuses a placeholder whose overloads disagree on its type rather than preferring one.
func (engine *Dialect) UntypedArgumentType(candidates []sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	if engine.settings.ParametersTypedFromContext {
		return sqlmodel.SQLType{}, false
	}
	if chosen, found := preferredStringCandidate(candidates); found {
		return chosen, true
	}
	preferred := -1
	for index := range candidates {
		if !dialectkit.IsNumericCategory(candidates[index]) {
			return sqlmodel.SQLType{}, false
		}
		if candidates[index].Category == sqlmodel.TypeCategoryFloat && candidates[index].Width == widthDouble {
			preferred = index
		}
	}
	if preferred < 0 {
		return sqlmodel.SQLType{}, false
	}
	return candidates[preferred], true
}

// CoreTypes returns PostgreSQL's core types. These are boolean, text, bigint for counts,
// json, integer for a LIMIT or OFFSET parameter and void, with no implicit row
// identifier.
//
// Returns dialect.CoreTypes which holds the core types.
func (engine *Dialect) CoreTypes() dialect.CoreTypes {
	return engine.coreTypes()
}

// BinaryResult types the PostgreSQL operators whose result differs from the common type
// of their operands. These are temporal arithmetic, such as the interval between two
// timestamps, a division of integers where the flavour makes it exact, concatenation,
// JSON extraction, the operators that test and yield a boolean, and the shifts.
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

// UnaryResult types NOT as a boolean that is NULL when its operand is.
//
// Takes operator (string) which is the operator.
//
// Returns sqlmodel.SQLType which is the result's type.
// Returns sqlmodel.FunctionNullableBehaviour which says when the result is NULL.
// Returns bool which is true only for NOT.
func (engine *Dialect) UnaryResult(operator string, _ sqlmodel.SQLType) (sqlmodel.SQLType, sqlmodel.FunctionNullableBehaviour, bool) {
	return engine.unaryResult(operator)
}

// ResolveFunctionCall resolves a function call using PostgreSQL overload rules.
//
// A generate_series called in a select list is typed by its bounds, as in FROM, and a
// function the flavour withholds, such as mode in CockroachDB, is left unresolved. A
// panic, in the resolver or a type hook, is recovered and returned as a
// dialectkit.PanicError, and its stack is logged once at Warn through the context's
// logger.
//
// Takes catalogue (*sqlmodel.Catalogue) which provides the registered functions to
// overload resolve against.
// Takes name (string) which is the function name to resolve, and whose schema qualifier
// does not change how the built-in rules type it.
// Takes argumentTypes ([]sqlmodel.SQLType) which gives the actual argument types of the
// call.
//
// Returns resolution (*ast.FunctionResolution) which describes the matched signature and
// coercions.
// Returns err (error) when no matching signature can be resolved or resolving panics.
func (engine *Dialect) ResolveFunctionCall(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	name string,
	_ string,
	argumentTypes []sqlmodel.SQLType,
) (resolution *ast.FunctionResolution, err error) {
	defer func() { dialectkit.Recover(ctx, "postgres: resolve function call", recover(), &resolution, &err) }()

	if _, withheld := engine.withheldFunctions[strings.ToLower(name)]; withheld {
		return nil, nil
	}
	if strings.EqualFold(name, seriesFunction) {
		if seriesType, typed := engine.seriesType(argumentTypes); typed {
			return &ast.FunctionResolution{
				ReturnType:        seriesType,
				NullingArgument:   0,
				NullableBehaviour: sqlmodel.FunctionNullableReturnsNullOnNull,
				DataAccess:        sqlmodel.DataAccessReadOnly,
				IsAggregate:       false,
				ReturnsSet:        true,
				ElementsKnown:     false,
			}, nil
		}
	}
	switch strings.ToLower(name) {
	case "coalesce", "greatest", "least":
		return engine.resolveCommonArgument(argumentTypes), nil
	}
	return resolveFunctionCall(catalogue, name, argumentTypes)
}

// LoadExtensionFunctions returns the signatures for a PostgreSQL extension. Each call
// returns signatures of its own, so a caller may change them without changing what a
// later call returns.
//
// A dialect with Flavour.BuiltinTrigrams loads none for pg_trgm, whose functions it has
// without the extension or not at all, and one with Flavour.BuiltinFuzzyMatching none for
// fuzzystrmatch.
//
// Takes name (string) which is the extension to look up.
//
// Returns []*sqlmodel.Function which lists the extension signatures, or nil when the
// extension is unknown.
func (engine *Dialect) LoadExtensionFunctions(name string) []*sqlmodel.Function {
	if engine.settings.BuiltinTrigrams && name == extensionTrigrams {
		return nil
	}
	if engine.settings.BuiltinFuzzyMatching && name == extensionFuzzyMatching {
		return nil
	}
	return copyExtensionFunctions(lookupExtensionFunctions(name))
}

// describe builds the dialect's description from its settings.
//
// Returns dialect.Info which describes the dialect, holding slices and maps of its own.
func (engine *Dialect) describe() dialect.Info {
	info := dialect.Info{
		NativeJSONSetting: "",
		Facts: dialect.Facts{
			Comments:         ast.DefaultSQLCommentStyle(),
			Lexical:          engine.settings.LexicalRules,
			Name:             engine.settings.Name,
			Family:           Family,
			OperatorFeatures: operatorFeatures,
			Identifiers:      sqlmodel.IdentifierCase{Unquoted: sqlmodel.IdentifierFoldingLower, Insensitive: false},
			Placeholders:     placeholderSyntax(),
			Returning:        ast.DataChangeInsert | ast.DataChangeUpdate | ast.DataChangeDelete,
			IdentifierQuote:  dialect.IdentifierQuote{Open: `"`, Close: `"`},
			Drivers:          []string{driverPgx},
			ToJSON:           "to_json",
			FloatBits:        dialect.FloatBitsSyntax{Single: "", Double: "", Arrow: ""},
			TextType:         "text",
			Filters:          dialect.FilterSyntax{Operators: filterOperators, JSONPathFunctions: nil, Casts: castForms, CastTypes: castTypes},
			Lists:            listSyntax,
			Pagination:       paginationSyntax,
			Ordering:         engine.settings.Ordering,
			MaxParameters:    maxParameters,
		},
		SchemaSearchPath:    engine.searchPath(),
		RowIDAliases:        nil,
		SystemColumns:       engine.settings.SystemColumns,
		SelectAliases:       ast.ClauseGroupBy | ast.ClauseOrderBy,
		SelectAliasOperands: 0,
		Expressions: ast.SQLFeaturesBase |
			ast.SQLFeatureScalarSubquery |
			ast.SQLFeatureWindowFunction |
			ast.SQLFeatureArraySubscript |
			ast.SQLFeatureJSONOp |
			ast.SQLFeatureBitwiseOp |
			ast.SQLFeatureStructFieldAccess,
		AsyncMutations:               false,
		ScalarFunctionsInFrom:        true,
		UngroupedColumns:             dialect.UngroupedColumnsRejected,
		ViewsFollowTheirTables:       false,
		ComputedTemporalAsText:       false,
		ColumnLists:                  dialect.ColumnListSyntax{ShortCTE: !engine.settings.StrictColumnLists, SurplusCTE: false, ShortDerived: true, NoDerivedLists: false},
		ViewsOnRename:                engine.settings.ViewsOnRename,
		ViewsOnDrop:                  dialect.ViewsRefuse,
		SchemaRules:                  engine.settings.SchemaRules,
		DDL:                          engine.settings.DDL,
		QueryTablesKeepNotNull:       false,
		FunctionOverloads:            true,
		DuplicateUniqueRefused:       false,
		SelectAliasesShadowColumns:   false,
		ForwardSelectAliases:         false,
		TableNameQualifiers:          false,
		NullableCorrelatedSubqueries: false,
		CoalesceTypedUpToNonNullable: false,
		RecursiveTypeSteps:           0,
		BareSelectAliases:            bareSelectAliases,
		ServerVersion:                engine.serverVersion,
		ServerVersions:               engine.settings.ServerVersions,
	}
	return info.Clone()
}

// placeholderSyntax returns the placeholder forms PostgreSQL accepts. $1 is numbered and
// :name is named, and statements execute with $N.
//
// Returns dialect.Placeholders which holds the forms.
func placeholderSyntax() dialect.Placeholders {
	return dialect.Placeholders{
		Sigils: []dialect.PlaceholderSigil{
			{Prefix: "$", Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNumbered},
			{Prefix: ":", Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNamed},
		},
		Execution:  dialect.PlaceholderSigil{Prefix: "$", Suffix: "", TypeSeparator: "", Kind: dialect.PlaceholderNumbered},
		Positional: dialect.PlaceholderSigil{},
		NamePrefix: "",
	}
}

// classify classifies one lexed statement by its leading words, by the flavour's INSERT
// words, and then by the first statement extension that claims it.
//
// Takes sql (string) which is the script the statement was read from.
// Takes statement (dialectkit.LexedStatement[tokenKind]) which is the statement.
//
// Returns *parsedStatement which is the classified statement.
func (engine *Dialect) classify(sql string, statement dialectkit.LexedStatement[tokenKind]) *parsedStatement {
	kind := classifyStatement(statement.Tokens)
	if opensInsert(statement.Tokens, engine.settings.InsertKeywords) {
		kind = statementKindInsert
	}
	extensionOwner := -1
	if len(engine.settings.StatementExtensions) > 0 {
		override, ownerIndex := classifyViaExtensionsIndexed(statement.Tokens, engine.settings.StatementExtensions)
		if override != statementKindUnknown {
			kind = override
			extensionOwner = ownerIndex
		}
	}
	return &parsedStatement{
		source:         sql,
		tokens:         statement.Tokens,
		kind:           kind,
		extensionOwner: extensionOwner,
		start:          statement.Span.Start,
		end:            statement.Span.End,
		overBudget:     statement.OverBudget,
	}
}

// finishDDL records unanalysed clauses and invokes the PostgreSQL extension hooks.
//
// Takes parsed (*parsedStatement) which identifies the statement kind.
// Takes statementParser (*parser) which consumed the statement.
// Takes mutation (*ast.SchemaChange) which may be nil for an unhandled statement.
//
// Returns *ast.SchemaChange which is the grammar's result.
// Returns error when a post-parse hook fails.
func (engine *Dialect) finishDDL(parsed *parsedStatement, statementParser *parser, mutation *ast.SchemaChange) (*ast.SchemaChange, error) {
	if statementParser.syntax.unmodelled != nil {
		return nil, statementParser.syntax.unmodelled
	}
	if mutation != nil {
		mutation.UnanalysedParts = append(mutation.UnanalysedParts, statementParser.unanalysedParts...)
	}

	if len(engine.settings.PostParseHooks) > 0 {
		hookContext := newParserContext(statementParser, engine)
		for index, hook := range engine.settings.PostParseHooks {
			if hookErr := hook(hookContext, parsed.kind, mutation); hookErr != nil {
				return mutation, fmt.Errorf("post-parse hook %d: %w", index, hookErr)
			}
		}
	}

	return mutation, nil
}

// searchPath returns the search path the database's sessions start with.
//
// Returns []string which is the path WithSearchPath set, or public alone.
func (engine *Dialect) searchPath() []string {
	if len(engine.settings.SearchPath) > 0 {
		return slices.Clone(engine.settings.SearchPath)
	}
	return []string{"public"}
}

// newStatementParser returns a parser over a statement's tokens, configured with the
// dialect's limits and types and the statement's source text. The parsers it starts for
// nested queries share its interrupt, so the whole statement's walk shares one budget.
//
// Takes interrupt (func() error) which stops the walk, as one dialectkit.WalkGuard built
// for the statement does.
// Takes parsed (*parsedStatement) which is the classified statement.
//
// Returns *parser which is ready to walk the statement.
func (engine *Dialect) newStatementParser(interrupt func() error, parsed *parsedStatement) *parser {
	statementParser := newParser(parsed.tokens)
	statementParser.Flavour = engine.settings.Flavour
	statementParser.Interrupt = interrupt
	statementParser.maxParseDepth = engine.settings.Limits.ParseDepth()
	statementParser.types = engine.typeResolver
	statementParser.functions = engine.functions
	statementParser.source = parsed.source
	statementParser.insertKeywords = engine.settings.InsertKeywords
	statementParser.namedNotNull = engine.settings.DDL.NotNullConstraintsNamed
	statementParser.reservedNames = engine.reservedNames
	statementParser.aliasKeywords = engine.aliasKeywords
	statementParser.checksTypeModifiers = true
	const firstSQLJSONTypeMajor = 17
	statementParser.jsonTypeKeyword = engine.serverVersion.AtLeast(firstSQLJSONTypeMajor, 0)
	statementParser.highestNumberedPlaceholder = highestPlaceholderNumber(parsed.tokens)
	return statementParser
}

// hasDDLHandler reports whether a built-in handler or the owning extension will parse the
// statement, so the token budget is only charged to statements the parser walks.
//
// Takes parsed (*parsedStatement) which is the classified statement.
//
// Returns bool which is true when dispatchDDL would invoke a parser for the statement.
func (engine *Dialect) hasDDLHandler(parsed *parsedStatement) bool {
	if parsed.kind < pgext.StatementKindExtensionBase {
		return int(parsed.kind) < len(ddlHandlers) && ddlHandlers[parsed.kind] != nil
	}
	return parsed.extensionOwner >= 0 && parsed.extensionOwner < len(engine.settings.StatementExtensions)
}

// dispatchDDL runs the DDL handler for a built-in or extension statement. If no handler
// claims the statement or its extension owner is invalid, post-parse hooks still run.
//
// Takes p (*parser) which is positioned at the start of the statement tokens.
// Takes parsed (*parsedStatement) which carries the statement kind and extension owner.
//
// Returns *ast.SchemaChange which describes the catalogue change, or nil.
// Returns bool which is true when a handler read the statement.
// Returns error when the claiming handler fails.
func (engine *Dialect) dispatchDDL(
	p *parser,
	parsed *parsedStatement,
) (*ast.SchemaChange, bool, error) {
	if parsed.kind < pgext.StatementKindExtensionBase {
		if int(parsed.kind) < len(ddlHandlers) && ddlHandlers[parsed.kind] != nil {
			mutation, err := ddlHandlers[parsed.kind](p, engine)
			return mutation, true, err
		}
		return nil, false, nil
	}
	if parsed.extensionOwner < 0 || parsed.extensionOwner >= len(engine.settings.StatementExtensions) {
		return nil, false, nil
	}
	ctx := newParserContext(p, engine)
	owner := engine.settings.StatementExtensions[parsed.extensionOwner]
	mutation, err := owner.Parse(ctx, parsed.kind)
	return mutation, true, err
}

// settings holds configuration for a PostgreSQL variant. Flavours such as CockroachDB,
// YugabyteDB or TimescaleDB add their own types, functions, hooks and statement
// extensions to it through the options, without forking the parser.
//
// Every option that registers something adds to what earlier options registered, so a
// flavour's own settings survive a caller's options of the same kind.
type settings struct {
	// SchemaRules is how the engine names an unnamed constraint or index. It is PostgreSQL's
	// unless WithSchemaRules sets it.
	SchemaRules dialect.SchemaRules

	// ReservedTables lists the keywords the engine refuses as a table's name in a
	// definition, replacing PostgreSQL's when set.
	ReservedTables string

	// BareAliasRefusals lists the keywords the engine refuses as an alias written straight
	// after a select item, replacing PostgreSQL's when set.
	BareAliasRefusals string

	// ReservedColumns lists the keywords the engine refuses as a column's name in a
	// definition, replacing PostgreSQL's when set.
	ReservedColumns string

	// StatementExtensions lets child engines recognise and parse SQL statements postgres
	// does not natively support.
	//
	// Extensions are consulted in registration order. Extension claims override built-in
	// classifications even when the built-in classifier already returned a non-unknown kind.
	// This is required to recognise function-call-form DDL like TimescaleDB's `SELECT
	// create_hypertable(...)` which the built-in classifier would otherwise route as a
	// SELECT. Only kinds from pgext.StatementKindExtensionBase up are honoured, and an
	// extension that returns a built-in kind is ignored.
	StatementExtensions []pgext.StatementExtensionPort

	// SystemColumns lists the columns the engine gives every table without the table
	// declaring them. It is set by WithSystemColumns, and PostgreSQL's when not.
	SystemColumns []string

	// WithheldFunctions holds the lower-cased names of the built-in functions left out of
	// the catalogue, before any extra function registers. Each WithoutBuiltinFunctions adds
	// to it.
	WithheldFunctions []string

	// PostParseHooks run in registration order after successful DDL dispatch, including
	// extension handlers and statements with no handler.
	//
	// Used by child engines to enrich mutations with engine-specific metadata. The mutation
	// may be nil.
	PostParseHooks []pgext.PostParseHook

	// InsertKeywords holds the upper-cased words that open an INSERT besides INSERT itself,
	// such as CockroachDB's UPSERT. Each WithInsertKeywords adds to it.
	InsertKeywords []string

	// RowValueTypeHooks holds the RowValueType hooks in registration order. The most
	// recently added hook is consulted first.
	RowValueTypeHooks []func(relation dialect.RowRelation) *sqlmodel.SQLType

	// AccessorTypes lists the types, by name, whose values -> applies to the value on its
	// left as the call of the accessor's function on it. WithAccessorArrows adds to it.
	AccessorTypes []string

	// SearchPath lists the schemas the database's sessions start with on their search path,
	// in order, as WithSearchPath sets them. It is empty for PostgreSQL's public alone.
	SearchPath []string

	// LexicalRules controls statement splitting and comment skipping and is reported through
	// Info.
	LexicalRules sqllex.Rules

	// ddlForVersion finalises the flavour's DDL facts once the configured release has been
	// resolved, including the default release.
	ddlForVersion func(*dialect.DDLRules, dialect.ServerVersion)

	// DDL lists how the engine applies DDL to its schema. It is PostgreSQL's as WithDDLRules
	// changes it.
	DDL dialect.DDLRules

	// Common holds the settings shared by base dialects.
	dialectkit.Common[*FunctionCatalogueBuilder]

	// Flavour holds the base grammar and type differences of a derived dialect.
	Flavour

	// Ordering is where the engine sorts NULL and how it writes a placement. It is set by
	// WithOrdering, and PostgreSQL's when not.
	Ordering dialect.OrderingSyntax
}

// ddlHandler is a function that parses a DDL statement into a catalogue mutation.
type ddlHandler func(*parser, *Dialect) (*ast.SchemaChange, error)

// queryAnalyser selects an analyser for the statement's kind.
//
// Statements claimed by extensions still use their leading keyword to select query
// analysis.
//
// Takes parsed (*parsedStatement) which is the classified statement.
//
// Returns func(*parser) (*ast.RawQueryAnalysis, error) which analyses the statement, or
// nil when the statement has nothing to analyse.
func queryAnalyser(parsed *parsedStatement) func(*parser) (*ast.RawQueryAnalysis, error) {
	if int(parsed.kind) < len(statementAnalysers) {
		return statementAnalysers[parsed.kind]
	}
	if len(parsed.tokens) == 0 {
		return nil
	}
	switch {
	case parsed.tokens[0].IsKeyword(tokenIdentifier, "CALL"):
		return (*parser).analyseCall
	case parsed.tokens[0].IsKeyword(tokenIdentifier, "SELECT"):
		return statementAnalysers[statementKindSelect]
	default:
		return nil
	}
}

// catalogueTableFunctionResult resolves the output columns of a user-defined
// set-returning function, as TableValuedFunctionFromCatalogue describes.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the registered function signatures. A
// nil argument holds none.
// Takes functionName (string) which is the bare or schema-qualified function name.
// Takes selectOverload (dialect.FunctionOverloadSelector) which selects the routine
// overload for the supplied argument types.
//
// Returns dialect.TableFunctionResult which describes the columns and whole-row type. A
// function with no known result shape gives no columns.
func catalogueTableFunctionResult(catalogue *sqlmodel.Catalogue, functionName string, selectOverload dialect.FunctionOverloadSelector) dialect.TableFunctionResult {
	schemaName, bareName := splitQualifiedName(functionName)
	var selected *sqlmodel.Function
	if selectOverload != nil && catalogueFunctionOverloaded(catalogue, schemaName, bareName) {
		selected = selectOverload()
		if selected == nil {
			return dialect.TableFunctionResult{}
		}
	}
	for schema, overloads := range catalogue.FunctionsOnPath(schemaName, bareName) {
		if selected != nil {
			if slices.Contains(overloads, selected) {
				return signatureColumns(catalogue, schema, bareName, selected)
			}
			continue
		}
		if result := overloadColumns(catalogue, schema, bareName, overloads); result.Columns != nil {
			return result
		}
	}
	return dialect.TableFunctionResult{}
}

// catalogueFunctionOverloaded reports whether a path contains several signatures.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the declarations.
// Takes schemaName (string) which qualifies the name, or is empty for the search path.
// Takes name (string) which is the unqualified function name.
//
// Returns bool which is true when argument matching can select a different signature.
func catalogueFunctionOverloaded(catalogue *sqlmodel.Catalogue, schemaName, name string) bool {
	count := 0
	for _, overloads := range catalogue.FunctionsOnPath(schemaName, name) {
		count += len(overloads)
		if count > 1 {
			return true
		}
	}
	return false
}

// splitQualifiedName splits "schema.name" into ("schema", "name").
//
// A bare identifier returns ("", name).
//
// Takes qualifiedName (string) which is the bare or schema-qualified name.
//
// Returns schema (string) which is the schema part, or empty for a bare name.
// Returns name (string) which is the bare name part.
func splitQualifiedName(qualifiedName string) (schema string, name string) {
	before, after, found := strings.Cut(qualifiedName, ".")
	if !found {
		return "", qualifiedName
	}
	return before, after
}

// overloadColumns resolves output columns from the first function overload with a known
// result shape, preferring set-returning overloads.
//
// Composite and table-row results expose their fields. Base types expose one column named
// after the function or its sole output parameter.
//
// Takes catalogue (*sqlmodel.Catalogue) which is searched for composite return types.
// Takes schema (*sqlmodel.Schema) which declares the overloads.
// Takes functionName (string) which is the bare function name.
// Takes signatures ([]*sqlmodel.Function) which are the schema's overloads of the
// function. A nil entry is skipped.
//
// Returns dialect.TableFunctionResult which describes the columns and row type, or holds
// no columns when no overload resolves.
func overloadColumns(
	catalogue *sqlmodel.Catalogue,
	schema *sqlmodel.Schema,
	functionName string,
	signatures []*sqlmodel.Function,
) dialect.TableFunctionResult {
	for _, returnsSet := range []bool{true, false} {
		for _, signature := range signatures {
			if signature == nil || signature.ReturnsSet != returnsSet {
				continue
			}
			if result := signatureColumns(catalogue, schema, functionName, signature); result.Columns != nil {
				return result
			}
		}
	}
	return dialect.TableFunctionResult{}
}

// signatureColumns returns the columns one row of a function's result has.
//
// Takes catalogue (*sqlmodel.Catalogue) which is searched for composite return types and
// tables.
// Takes schema (*sqlmodel.Schema) which declares the function.
// Takes functionName (string) which is the bare function name.
// Takes signature (*sqlmodel.Function) which is the overload.
//
// Returns dialect.TableFunctionResult which describes the signature's fields and
// whole-row type when its shape is known.
func signatureColumns(
	catalogue *sqlmodel.Catalogue,
	schema *sqlmodel.Schema,
	functionName string,
	signature *sqlmodel.Function,
) dialect.TableFunctionResult {
	if result := resolveCompositeColumns(catalogue, schema, signature.ReturnType); result.Columns != nil {
		return result
	}
	if result := rowTypeColumns(catalogue, signature.ReturnType); result.Columns != nil {
		return result
	}
	if column, isBase := baseTypeColumn(catalogue, cmp.Or(signature.ResultName, functionName), signature.ReturnType); isBase {
		return dialect.TableFunctionResult{Columns: []ast.ScopedColumn{column}, RowType: nil}
	}
	return dialect.TableFunctionResult{}
}

// rowTypeColumns resolves a function's table-row return type to its columns. Every column
// is nullable because row types omit table NOT NULL constraints and a single-row function
// may return a row of NULLs.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the tables.
// Takes returnType (sqlmodel.SQLType) which is the function's return type.
//
// Returns dialect.TableFunctionResult which describes the row and its visible fields, or
// holds no columns when the return type names no table.
func rowTypeColumns(catalogue *sqlmodel.Catalogue, returnType sqlmodel.SQLType) dialect.TableFunctionResult {
	if catalogue == nil || returnType.EngineName == "" ||
		(returnType.Category != sqlmodel.TypeCategoryUnknown && returnType.Category != sqlmodel.TypeCategoryComposite) {
		return dialect.TableFunctionResult{}
	}
	table := catalogue.LookupTable(returnType.Schema, returnType.EngineName)
	if table == nil {
		return dialect.TableFunctionResult{}
	}
	columns := make([]ast.ScopedColumn, 0, len(table.Columns))
	for index := range table.Columns {
		if table.Columns[index].Hidden {
			continue
		}
		columns = append(columns, ast.ScopedColumn{
			Origin:   sqlmodel.ColumnOrigin{},
			Name:     table.Columns[index].Name,
			SQLType:  table.Columns[index].SQLType,
			Nullable: true,
		})
	}
	row := sqlmodel.NewSQLType(sqlmodel.TypeCategoryComposite, cmp.Or(table.Name, returnType.EngineName))
	row.Schema = cmp.Or(table.Schema, returnType.Schema)
	return dialect.TableFunctionResult{Columns: columns, RowType: &row}
}

// baseTypeColumn returns the one column a function returning a base type, or a set of
// one, produces.
//
// Takes catalogue (*sqlmodel.Catalogue) which resolves an enum or domain return type.
// Takes columnName (string) which names the column.
// Takes returnType (sqlmodel.SQLType) which is the function's return type.
//
// Returns ast.ScopedColumn which is the column.
// Returns bool which is false when the return type is not a known base type, such as
// record, whose columns only a column definition list gives.
func baseTypeColumn(catalogue *sqlmodel.Catalogue, columnName string, returnType sqlmodel.SQLType) (ast.ScopedColumn, bool) {
	resolved := catalogue.ResolveNamedType(returnType)
	if resolved.Category == sqlmodel.TypeCategoryUnknown || resolved.Category == sqlmodel.TypeCategoryComposite ||
		strings.EqualFold(resolved.EngineName, recordTypeName) {
		return ast.ScopedColumn{}, false
	}
	return ast.ScopedColumn{Origin: sqlmodel.ColumnOrigin{}, Name: columnName, SQLType: resolved, Nullable: true}, true
}

// resolveCompositeColumns finds the columns of a composite return type.
//
// Takes catalogue (*sqlmodel.Catalogue) which is searched when the type lives in a
// different schema than the declaring schema.
// Takes declaringSchema (*sqlmodel.Schema) which is searched first for the composite type
// definition.
// Takes returnType (sqlmodel.SQLType) which carries the composite type name and optional
// schema qualifier.
//
// Returns dialect.TableFunctionResult which holds the composite fields and the type that
// declares them. A missing composite gives no columns.
func resolveCompositeColumns(
	catalogue *sqlmodel.Catalogue,
	declaringSchema *sqlmodel.Schema,
	returnType sqlmodel.SQLType,
) dialect.TableFunctionResult {
	typeName := returnType.EngineName
	if typeName == "" {
		return dialect.TableFunctionResult{}
	}

	schema := declaringSchema
	if returnType.Schema != "" && (declaringSchema == nil || returnType.Schema != declaringSchema.Name) {
		if catalogue == nil {
			return dialect.TableFunctionResult{}
		}
		targetSchema := catalogue.Schemas[catalogue.Key(returnType.Schema)]
		if targetSchema == nil {
			return dialect.TableFunctionResult{}
		}
		schema = targetSchema
	}
	if schema == nil {
		return dialect.TableFunctionResult{}
	}

	compositeType := schema.CompositeTypes[typeName]
	if compositeType == nil {
		return dialect.TableFunctionResult{}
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
	result := dialect.TableFunctionResult{Columns: columns, RowType: nil}
	if !compositeType.Anonymous {
		row := sqlmodel.NewSQLType(sqlmodel.TypeCategoryComposite, cmp.Or(compositeType.Name, typeName))
		row.Schema = cmp.Or(compositeType.Schema, schema.Name)
		result.RowType = &row
	}
	return result
}

// preferredStringCandidate picks the string type PostgreSQL gives an argument of unknown
// type when an overload takes a string. It picks text, the preferred string type, when an
// overload takes it, and otherwise the first string type.
//
// Takes candidates ([]sqlmodel.SQLType) which holds the overloads' declared types.
//
// Returns sqlmodel.SQLType which is the chosen string type.
// Returns bool which is false when no overload takes a string.
func preferredStringCandidate(candidates []sqlmodel.SQLType) (sqlmodel.SQLType, bool) {
	first := -1
	for index := range candidates {
		if candidates[index].Category != sqlmodel.TypeCategoryText {
			continue
		}
		if strings.EqualFold(candidates[index].EngineName, typeText.EngineName) {
			return candidates[index], true
		}
		if first < 0 {
			first = index
		}
	}
	if first < 0 {
		return sqlmodel.SQLType{}, false
	}
	return candidates[first], true
}

// statementAnalyser picks the analyser for a statement, which for CREATE TABLE ... AS is
// the analyser of the query that fills the table.
//
// Takes parsed (*parsedStatement) which is the statement.
//
// Returns func(*parser) (*ast.RawQueryAnalysis, error) which analyses the statement, or
// nil when the statement has nothing to analyse.
// Returns *parsedStatement which is the statement to walk, without a closing WITH [NO]
// DATA.
// Returns int which indexes the token the walk starts at.
func statementAnalyser(parsed *parsedStatement) (func(*parser) (*ast.RawQueryAnalysis, error), *parsedStatement, int) {
	if analyser := queryAnalyser(parsed); analyser != nil {
		return analyser, parsed, 0
	}
	if parsed.kind != statementKindCreateTable {
		return nil, parsed, 0
	}
	queryStart := createTableQueryStart(parsed.tokens)
	if queryStart == 0 {
		return nil, parsed, 0
	}
	return (*parser).analyseCreateTableQuery, withoutDataClause(parsed), queryStart
}

// createTableQueryStart finds the query a CREATE TABLE ... AS statement fills its table
// from.
//
// Takes tokens ([]token) which are the statement's tokens.
//
// Returns int which indexes the query's first token, or 0 when the table is not filled
// from a query, as with CREATE TABLE ... AS EXECUTE.
func createTableQueryStart(tokens []token) int {
	start := dialectkit.CreateTableQueryStart(tokens, tokenIdentifier, tokenLeftParen, tokenRightParen, false)
	if start < 0 {
		return 0
	}
	first := tokens[start]
	if first.Kind == tokenLeftParen || slices.Contains(createTableQueryWords, first.Keyword(tokenIdentifier)) {
		return start
	}
	return 0
}

// withoutDataClause returns the statement without the WITH [NO] DATA that may close a
// CREATE TABLE ... AS statement, which says whether the table is filled and is not part
// of its query.
//
// Takes parsed (*parsedStatement) which is the statement.
//
// Returns *parsedStatement which is the statement without the clause, or the statement
// itself when it has none.
func withoutDataClause(parsed *parsedStatement) *parsedStatement {
	end := len(parsed.tokens)
	for end > 0 && (parsed.tokens[end-1].Kind == tokenSemicolon || parsed.tokens[end-1].Kind == tokenEOF) {
		end--
	}
	if end < 2 || !parsed.tokens[end-1].IsKeyword(tokenIdentifier, "DATA") {
		return parsed
	}
	clause := end - 2
	if parsed.tokens[clause].IsKeyword(tokenIdentifier, "NO") {
		clause--
	}
	if clause < 0 || !parsed.tokens[clause].IsKeyword(tokenIdentifier, keywordWITH) {
		return parsed
	}
	trimmed := *parsed
	trimmed.tokens = slices.Concat(parsed.tokens[:clause], parsed.tokens[end:])
	return &trimmed
}
