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

package catalogue

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/logging"
	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// maxBodyStatements bounds how many statements of a SQL function body are analysed one
	// by one, and a longer body is classified by a scan of its text.
	maxBodyStatements = 256
)

var (
	// nonSQLBodyKeywords holds the control-flow and SQL keywords that may appear immediately
	// before a parenthesis in a function body but are not function calls. Excluding them
	// keeps bodyScanner.calledFunctions from recording control structures as callees and
	// seeding the data-access call graph with noise.
	nonSQLBodyKeywords = map[string]struct{}{
		"if": {}, "elsif": {}, "elseif": {}, "while": {}, "for": {}, "case": {}, "when": {},
		"and": {}, "or": {}, "not": {}, "in": {}, "exists": {}, "values": {}, "select": {},
		"return": {}, "loop": {}, "raise": {}, "foreach": {}, "array": {}, "row": {}, "with": {},
		"using": {}, "on": {}, "as": {}, "then": {}, "else": {}, "over": {}, "filter": {},
		"any": {}, "all": {}, "some": {}, "distinct": {}, "from": {}, "join": {}, "lateral": {},
		"where": {}, "by": {}, "group": {}, "like": {}, "between": {}, "set": {}, "limit": {},
		"offset": {}, "perform": {}, "is": {}, "coalesce": {}, "nullif": {}, "greatest": {},
		"least": {}, "cast": {}, "extract": {}, "position": {}, "substring": {}, "overlay": {},
	}

	// relationKeywords holds the words after which a name followed by a parenthesis names a
	// relation and its columns, as in INSERT INTO audit (note), rather than a call.
	relationKeywords = map[string]struct{}{
		"into": {}, "table": {}, "references": {},
	}

	// dataChangeKeywords holds the statement keywords that change data or schema, so a body
	// holding any of them as a word, outside its strings and comments, writes.
	dataChangeKeywords = map[string]struct{}{
		"insert": {}, "update": {}, "delete": {}, "truncate": {}, "merge": {},
		"create": {}, "drop": {}, "alter": {},
	}

	// statementKeywords holds the keywords that start a statement which changes data, the
	// schema or the session, or runs SQL a scan cannot read, as EXECUTE of dynamic SQL does.
	//
	// Keywords such as comment, lock, call and copy can also be column names. They count
	// only at the start of a statement with the required following word, matched without
	// regard to case. Each map value names that word, and an empty value allows any operand.
	statementKeywords = map[string]string{
		"execute": "", "call": "", "copy": "", "refresh": "MATERIALIZED", "lock": "", "notify": "",
		"grant": "", "revoke": "", "vacuum": "", "reindex": "", "cluster": "", "import": "FOREIGN",
		"comment": "ON", "security": "LABEL",
	}

	// standaloneStatementKeywords holds the statement keywords whose statement may end right
	// after them, as VACUUM; does.
	standaloneStatementKeywords = map[string]struct{}{
		"vacuum": {}, "reindex": {}, "cluster": {},
	}

	// statementOpeners holds the words after which a procedural body starts a statement,
	// which are those that open a block, a branch or the body of a loop.
	statementOpeners = map[string]struct{}{
		"begin": {}, "then": {}, "else": {}, "loop": {}, "do": {}, "repeat": {},
	}

	// dynamicStatementOpeners holds the words after which EXECUTE runs dynamic SQL inside
	// another statement.
	//
	// Examples include RETURN QUERY EXECUTE, FOR ... IN EXECUTE and OPEN ... FOR EXECUTE.
	dynamicStatementOpeners = map[string]struct{}{
		"query": {}, "in": {}, "for": {},
	}

	// expressionContinuations holds the words that, after a word, show the word is an
	// operand in an expression, such as a column in a CASE branch, rather than a statement
	// keyword.
	expressionContinuations = map[string]struct{}{
		"end": {}, "else": {}, "elsif": {}, "elseif": {}, "when": {}, "then": {}, "from": {}, "as": {},
		"is": {}, "and": {}, "or": {}, "not": {}, "in": {}, "like": {}, "between": {},
		"collate": {},
	}
)

// bodyScanner reads a function body with the dialect's lexical rules to find the names
// the body calls and whether it changes data.
//
// Strings, comments and quoted identifiers are told apart from code, so a word inside a
// string literal or a comment is never taken for a call or a statement.
type bodyScanner struct {
	// builtinTypes holds the dialect's built-in type names, so a type with a modifier, such
	// as numeric(10, 2) in a declaration, is not taken for a call.
	builtinTypes *ast.TypeCatalogue

	// builtinFunctions holds the dialect's built-in functions, and a name that is both a
	// type and a function is still a call.
	builtinFunctions *ast.FunctionCatalogue

	// wordOperators holds the dialect's further comparison operators that are spelt as a
	// word, such as ILIKE, in lower case. After a statement keyword they show the keyword is
	// an operand, as the expression continuations do.
	wordOperators map[string]struct{}

	// rules is how the dialect writes SQL.
	rules sqllex.Rules

	// identifiers is how the dialect folds a name written without quotes, so a called name
	// is recorded as the dialect reads it.
	identifiers sqlmodel.IdentifierCase
}

// newBodyScanner returns the body scanner for a dialect.
//
// Takes engine (dialect.DialectPort) which supplies the built-in types and functions.
// Takes info (*dialect.Info) which supplies the lexical rules and operators.
//
// Returns bodyScanner which is ready to scan bodies.
func newBodyScanner(engine dialect.DialectPort, info *dialect.Info) bodyScanner {
	return bodyScanner{
		builtinTypes:     engine.BuiltinTypes(),
		builtinFunctions: engine.BuiltinFunctions(),
		wordOperators:    wordOperatorsOf(info.Filters.Operators),
		rules:            info.Lexical,
		identifiers:      info.Identifiers,
	}
}

// calledFunctions extracts the names of the functions a body calls, as the dialect reads
// them, with a word folded as the dialect folds an unquoted name, and a quoted name as
// written.
//
// The names let the data-access call graph flow a writing callee's classification to the
// caller. A plpgsql body that mutates indirectly (for example PERFORM write_audit()) is
// otherwise scanned only for data-changing keywords and so is wrongly classified
// read-only and routed to a read replica.
//
// A call is a name, optionally qualified by dots, followed by an opening parenthesis. A
// control-flow or SQL keyword, a relation named after INTO, TABLE or REFERENCES, and a
// built-in type name that is not also a built-in function are not calls. A qualified call
// (audit.write_event(...)) is recorded under its dotted form to match the signature
// index. Over-recording a name that is not a known function is harmless when the name
// resolves to nothing that writes.
//
// Takes body (string) which holds the function body text to scan.
//
// Returns []string which holds the unique called-function names, sorted, or nil if none.
func (scanner bodyScanner) calledFunctions(body string) []string {
	tokens := sqllex.SignificantTokens(scanner.rules, body)
	seen := make(map[string]struct{})
	for index := 0; index < len(tokens); {
		name, next, ok := scanner.calledNameAt(tokens, index)
		index = next
		if ok {
			seen[name] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	return slices.Sorted(maps.Keys(seen))
}

// calledNameAt reads, starting at index, a possibly qualified name followed by an opening
// parenthesis that is a call.
//
// Takes tokens ([]sqllex.Token) which are the body's significant tokens.
// Takes index (int) which is the position to begin reading from.
//
// Returns string which is the callee name, as the dialect reads it, when ok is true.
// Returns int which is the position to continue scanning from.
// Returns bool which is true when a callee name was recognised.
func (scanner bodyScanner) calledNameAt(tokens []sqllex.Token, index int) (string, int, bool) {
	if !isNameToken(tokens[index]) {
		return "", index + 1, false
	}
	start := index
	parts := []string{scanner.nameText(tokens[index])}
	index++
	for index+1 < len(tokens) && tokens[index].Raw == "." && isNameToken(tokens[index+1]) {
		parts = append(parts, scanner.nameText(tokens[index+1]))
		index += 2
	}
	if index >= len(tokens) || tokens[index].Raw != "(" {
		return "", index, false
	}
	if start > 0 && tokens[start-1].Kind == sqllex.KindWord {
		if _, relation := relationKeywords[strings.ToLower(tokens[start-1].Raw)]; relation {
			return "", index, false
		}
	}
	name := strings.Join(parts, ".")
	if len(parts) == 1 && !scanner.isCall(tokens[start], strings.ToLower(name)) {
		return "", index, false
	}
	return name, index, true
}

// isCall reports whether an unqualified name followed by a parenthesis is a call rather
// than a keyword or a type modifier.
//
// Takes token (sqllex.Token) which is the name's token.
// Takes name (string) which is the lower-case name.
//
// Returns bool which is true when the name is a call.
func (scanner bodyScanner) isCall(token sqllex.Token, name string) bool {
	if token.Kind != sqllex.KindWord {
		return true
	}
	if _, keyword := nonSQLBodyKeywords[name]; keyword {
		return false
	}
	if scanner.builtinTypes == nil {
		return true
	}
	if _, isType := scanner.builtinTypes.Types[name]; !isType {
		return true
	}
	if scanner.builtinFunctions == nil {
		return false
	}
	_, isFunction := scanner.builtinFunctions.Functions[name]
	return isFunction
}

// nameText returns the name a token spells as the dialect reads it. A word is folded as
// the dialect folds an unquoted name, and a quoted identifier is read as written between
// its quotes, with each doubled quote read as one.
//
// Takes token (sqllex.Token) which is a word or quoted identifier.
//
// Returns string which is the name.
func (scanner bodyScanner) nameText(token sqllex.Token) string {
	if token.Kind == sqllex.KindQuotedIdentifier && len(token.Raw) >= 2 {
		return quotedIdentifierText(token.Raw)
	}
	return scanner.identifiers.Fold(token.Raw, false)
}

// dataAccess classifies a body by whether it changes data. A body changes data when it
// holds a data-changing statement keyword as a word outside its strings and comments, or
// starts a statement with another keyword that writes or runs SQL the scan cannot read,
// such as EXECUTE, CALL or COPY.
//
// Takes body (string) which holds the function body text to scan.
//
// Returns sqlmodel.FunctionDataAccess which is DataAccessModifiesData when the body
// writes, or DataAccessReadOnly otherwise.
func (scanner bodyScanner) dataAccess(body string) sqlmodel.FunctionDataAccess {
	tokens := sqllex.SignificantTokens(scanner.rules, body)
	for index, token := range tokens {
		if token.Kind != sqllex.KindWord {
			continue
		}
		word := strings.ToLower(token.Raw)
		if _, changes := dataChangeKeywords[word]; changes || scanner.startsWritingStatement(tokens, index, word) {
			return sqlmodel.DataAccessModifiesData
		}
	}
	return sqlmodel.DataAccessReadOnly
}

// startsWritingStatement reports whether a word starts a statement that writes or runs
// SQL a scan cannot read. Such a word is a statement keyword, sits where a statement
// starts, and is followed by what that statement needs.
//
// Takes tokens ([]sqllex.Token) which are the body's significant tokens.
// Takes index (int) which is the word's position.
// Takes word (string) which is the word, in lower case.
//
// Returns bool which is true when the word starts such a statement.
func (scanner bodyScanner) startsWritingStatement(tokens []sqllex.Token, index int, word string) bool {
	follower, isStatementKeyword := statementKeywords[word]
	if !isStatementKeyword {
		return false
	}
	if !atStatementStart(tokens, index) && (word != "execute" || !followsWord(tokens, index, dynamicStatementOpeners)) {
		return false
	}
	if index+1 >= len(tokens) || tokens[index+1].Raw == ";" {
		_, standalone := standaloneStatementKeywords[word]
		return standalone
	}
	next := tokens[index+1]
	if follower != "" {
		return next.Kind == sqllex.KindWord && strings.EqualFold(next.Raw, follower)
	}
	return scanner.beginsOperand(next)
}

// beginsOperand reports whether a token can begin what a statement keyword acts on, such
// as a name, a string, a parameter or an opening parenthesis, but not an operator, the
// dialect's word operators included, or a word that continues an expression.
//
// Takes token (sqllex.Token) which is the token after the keyword.
//
// Returns bool which is true when the token can begin the statement's operand.
func (scanner bodyScanner) beginsOperand(token sqllex.Token) bool {
	switch token.Kind {
	case sqllex.KindWord:
		word := strings.ToLower(token.Raw)
		_, continues := expressionContinuations[word]
		_, isOperator := scanner.wordOperators[word]
		return !continues && !isOperator
	case sqllex.KindQuotedIdentifier, sqllex.KindString, sqllex.KindParameter:
		return true
	default:
		return token.Raw == "("
	}
}

// applyCreateFunction registers the function signature and resolves its SQL body when
// present.
//
// The dialect's identifier rules distinguish overloads. IF NOT EXISTS preserves an
// existing signature. Argument and return types resolve against catalogue enums,
// composites and domains.
//
// Takes mutation (*ast.CreateFunction) which holds the function signature and body.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the migration that declared
// the object.
//
// Returns error when the mutation is missing a function signature.
func (b *catalogueBuilder) applyCreateFunction(ctx context.Context, mutation *ast.CreateFunction, origin sqlmodel.MigrationOrigin) error {
	schema := b.resolveSchema(mutation.Name.Schema)
	if mutation.Function == nil || mutation.Function.Function == nil {
		return refused(errMalformedMutation, "CREATE FUNCTION mutation missing function signature")
	}
	function := mutation.Function.Function
	function.Origin = origin

	if function.IsStrict {
		function.NullableBehaviour = sqlmodel.FunctionNullableReturnsNullOnNull
	}

	b.attachReturnsTableColumns(schema, mutation, origin)
	b.resolveFunctionTypes(function)

	b.resolveFunctionBody(ctx, mutation.Function)

	if function.MinArguments == 0 {
		function.MinArguments = leadingRequiredArguments(function.Arguments)
	}

	functionName := b.key(mutation.Name.Name)
	if !b.info.FunctionOverloads {
		return b.placeOnlyFunction(schema, functionName, mutation)
	}
	for index, overload := range schema.Functions[functionName] {
		if b.sameName(overload.Name, function.Name) && resolve.ArgumentTypesMatch(overload.Arguments, function.Arguments) {
			switch {
			case mutation.IfNotExists:
			case !mutation.Replaces:
				return duplicateObject("function %s already exists with the same argument types", function.Name)
			default:
				delete(b.procedureInputs, overload)
				schema.Functions[functionName][index] = function
				b.rememberProcedureInputs(function, mutation.ProcedureInputs)
			}
			return nil
		}
	}

	schema.Functions[functionName] = append(schema.Functions[functionName], function)
	b.rememberProcedureInputs(function, mutation.ProcedureInputs)
	return nil
}

// placeOnlyFunction files a function on an engine without overloads, where a function of
// the name, whatever its arguments, is refused unless the statement says OR REPLACE,
// which replaces it. A procedure and a function keep apart, as MySQL keeps them.
//
// Takes schema (*sqlmodel.Schema) which is the schema the function goes to.
// Takes key (string) which is the function's catalogue key.
// Takes mutation (*ast.CreateFunction) which holds the function.
//
// Returns error when a function of the name exists and the statement is refused.
func (*catalogueBuilder) placeOnlyFunction(schema *sqlmodel.Schema, key string, mutation *ast.CreateFunction) error {
	function := mutation.Function.Function
	index := slices.IndexFunc(schema.Functions[key], func(existing *sqlmodel.Function) bool {
		return existing.IsProcedure == function.IsProcedure
	})
	switch {
	case index < 0:
		schema.Functions[key] = append(schema.Functions[key], function)
	case mutation.IfNotExists:
	case !mutation.Replaces:
		return duplicateObject("function %s already exists", function.Name)
	default:
		schema.Functions[key][index] = function
	}
	return nil
}

// resolveFunctionTypes resolves a function's argument and return types against the
// catalogue's enums, composite types and domains, as a column's type is resolved, so a
// function taking or returning an enum carries its values.
//
// Takes function (*sqlmodel.Function) which is the function, changed in place.
func (b *catalogueBuilder) resolveFunctionTypes(function *sqlmodel.Function) {
	for index := range function.Arguments {
		function.Arguments[index].Type = b.resolveNestedTypeName(function.Arguments[index].Type, 0)
	}
	function.ReturnType = b.resolveNestedTypeName(function.ReturnType, 0)
}

// attachReturnsTableColumns represents RETURNS TABLE columns or multiple output
// parameters as a composite return type in the function's schema.
//
// Takes schema (*sqlmodel.Schema) which holds the synthetic composite type.
// Takes mutation (*ast.CreateFunction) which carries the signature and column.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the migration that declared
// the object.
func (b *catalogueBuilder) attachReturnsTableColumns(
	schema *sqlmodel.Schema,
	mutation *ast.CreateFunction, origin sqlmodel.MigrationOrigin,
) {
	signature := mutation.Function.Function
	if len(mutation.Columns) == 0 {
		return
	}
	if signature.ReturnType.EngineName != "" {
		return
	}

	syntheticName := syntheticTableReturnTypeName(signature)
	if _, exists := schema.CompositeTypes[b.key(syntheticName)]; !exists {
		fields := make([]sqlmodel.Column, len(mutation.Columns))
		for index := range mutation.Columns {
			fields[index] = mutation.Columns[index]
			fields[index].Origin = origin
			b.resolveCustomColumnType(&fields[index])
		}
		schema.CompositeTypes[b.key(syntheticName)] = &sqlmodel.CompositeType{
			Anonymous: true,
			Name:      syntheticName,
			Schema:    schema.Name,
			Fields:    fields,
			Origin:    origin,
		}
	}

	signature.ReturnType = sqlmodel.SQLType{
		Category:     sqlmodel.TypeCategoryComposite,
		EngineName:   syntheticName,
		Schema:       schema.Name,
		Precision:    nil,
		Scale:        nil,
		Length:       nil,
		ElementType:  nil,
		EnumValues:   nil,
		StructFields: nil,
		KeyType:      nil,
		UnionMembers: nil,
		Nullable:     false,
		Width:        0,
		Temporal:     sqlmodel.TemporalKindNone,
		Network:      sqlmodel.NetworkKindNone,
		Unsigned:     false,
		TimeZone:     false,
		Monetary:     false,
		BinaryForm:   false,
	}
}

// resolveFunctionBody analyses the function body to determine data access level and
// return type. SQL-language functions are fully parsed and analysed, and other languages
// are scanned for DML keywords.
//
// When the dialect has parsed the body into the definition's Body, the shared
// engine-agnostic analyser handles it instead of the BodySQL branches. If inference
// fails, the function still registers with its existing ReturnType so downstream
// resolution can find it by name.
//
// Takes definition (*ast.FunctionDefinition) which holds the function body and the
// signature to populate.
func (b *catalogueBuilder) resolveFunctionBody(ctx context.Context, definition *ast.FunctionDefinition) {
	if definition.Body != nil {
		b.analyseBodyExpressionFunction(ctx, definition)
		return
	}

	if definition.BodySQL == "" {
		return
	}

	if strings.EqualFold(definition.Language, "sql") && b.analyseSQLFunctionBody(ctx, definition.Function) {
		return
	}

	b.scanFunctionBody(definition.Function)
}

// scanFunctionBody records the functions a body calls and, when the function declares no
// data access, classifies it by whether the body changes data.
//
// It serves the bodies the dialect cannot analyse as a query. These are procedural
// bodies, and SQL bodies such as a single RETURN expression that are not one complete
// query.
//
// Takes signature (*sqlmodel.Function) which holds the body and receives its data access.
func (b *catalogueBuilder) scanFunctionBody(signature *sqlmodel.Function) {
	scanner := newBodyScanner(b.engine, &b.info)
	if _, recorded := b.calledFunctions[signature]; !recorded {
		b.calledFunctions[signature] = scanner.calledFunctions(signature.BodySQL)
	}
	if signature.DataAccess == sqlmodel.DataAccessUnknown {
		signature.DataAccess = scanner.dataAccess(signature.BodySQL)
	}
}

// analyseBodyExpressionFunction runs the shared function-body analyser against a
// definition whose Body was populated by the dialect. The local type resolver mirrors the
// construction in analyseSQLFunctionBody so both paths share the same catalogue, function
// resolver, and engine type-system port.
//
// A non-nil error from analyseFunctionBody is non-fatal. The function still registers in
// the catalogue with whatever ReturnType was previously assigned so downstream resolvers
// can look it up by name even when body inference degrades. The failure is logged at the
// internal level, and a panic is reported as a Q070 error on the statement.
//
// Takes definition (*ast.FunctionDefinition) which holds the parsed Body and
// BodyParameters and whose signature receives an inferred ReturnType when the prior
// ReturnType.Category was Unknown.
func (b *catalogueBuilder) analyseBodyExpressionFunction(ctx context.Context, definition *ast.FunctionDefinition) {
	ctx, logger := logging.From(ctx)
	analyseErr := b.guardBody(ctx, definition.Function, "analysing", func() error {
		resolver := resolve.NewCatalogueResolver(b.bound, b.catalogue).ForQuery()
		return analyseFunctionBody(ctx, definition, resolver)
	})
	if analyseErr != nil && !errors.Is(analyseErr, fault.ErrPanic) {
		logger.Log(ctx, logging.LevelInternal, "function body inference degraded; registering with prior return type",
			slog.String("function", definition.Name),
			logging.ErrAttr(analyseErr),
		)
	}
}

// analyseSQLFunctionBody analyses a SQL function's calls, data access and return type.
//
// Every statement of the body is analysed. The function changes data when any of them
// does, the calls of all of them are recorded, and the last statement alone gives the
// return type. If parsing or analysing any statement fails, the caller falls back to
// scanning the body so its called functions can still be recorded.
//
// Takes signature (*sqlmodel.Function) which holds the SQL body and receives the analysis
// results.
//
// Returns bool which is true when the body was analysed as queries.
func (b *catalogueBuilder) analyseSQLFunctionBody(ctx context.Context, signature *sqlmodel.Function) bool {
	analyses := b.analyseBodyStatements(ctx, signature)
	if len(analyses) == 0 {
		return false
	}
	for _, analysis := range analyses {
		if !analysis.ReadOnly && !analysedAsStatement(analysis) {
			return false
		}
	}

	b.recordBodyCalls(signature, analyses)
	if signature.DataAccess == sqlmodel.DataAccessUnknown {
		signature.DataAccess = sqlmodel.DataAccessReadOnly
		if slices.ContainsFunc(analyses, func(analysis *ast.RawQueryAnalysis) bool { return !analysis.ReadOnly }) {
			signature.DataAccess = sqlmodel.DataAccessModifiesData
		}
	}
	if signature.ReturnType.Category == sqlmodel.TypeCategoryUnknown && !signature.ReturnsSet && !b.returnsVoid(signature) {
		b.inferBodyReturnType(ctx, signature, analyses[len(analyses)-1])
	}
	return true
}

// returnsVoid reports whether a function declares that it returns nothing, by the
// dialect's void type, as a procedure without output parameters does, so its body's last
// statement does not type its result.
//
// Takes signature (*sqlmodel.Function) which is the function.
//
// Returns bool which is true when the return type is the dialect's void type.
func (b *catalogueBuilder) returnsVoid(signature *sqlmodel.Function) bool {
	void := b.engine.CoreTypes().Void
	return void.EngineName != "" && signature.ReturnType.Category == void.Category &&
		strings.EqualFold(signature.ReturnType.EngineName, void.EngineName)
}

// analyseBodyStatements parses a SQL function body and analyses each of its statements
// against the catalogue as it stands.
//
// It returns nil for a parse or analysis failure, or a body exceeding maxBodyStatements.
// Failures are logged at the internal level. A panic produces Q070, and an analysis with
// a nil node produces Q030, both reported on the statement.
//
// Takes signature (*sqlmodel.Function) which holds the SQL body.
//
// Returns []*ast.RawQueryAnalysis which holds one analysis per statement, in order, or
// nil when the body does not parse or a statement does not analyse.
func (b *catalogueBuilder) analyseBodyStatements(ctx context.Context, signature *sqlmodel.Function) []*ast.RawQueryAnalysis {
	var statements []ast.ParsedStatement
	parseError := b.guardBody(ctx, signature, "parsing", func() error {
		var err error
		statements, err = b.engine.ParseStatements(ctx, signature.BodySQL)
		return err
	})
	if parseError != nil {
		b.logBodyFallback(ctx, "function body parse degraded; scanning the body instead", signature, parseError)
		return nil
	}
	if len(statements) == 0 || len(statements) > maxBodyStatements {
		return nil
	}

	analyses := make([]*ast.RawQueryAnalysis, 0, len(statements))
	for _, statement := range statements {
		var analysis *ast.RawQueryAnalysis
		analysisError := b.guardBody(ctx, signature, "analysing", func() error {
			var err error
			analysis, err = b.engine.AnalyseQuery(ctx, b.catalogue, statement)
			return err
		})
		if analysisError != nil {
			b.logBodyFallback(ctx, "function body analysis degraded; scanning the body instead", signature, analysisError)
			return nil
		}
		if analysis == nil {
			return nil
		}
		if problem := resolve.ValidateAnalysis(analysis); problem != nil {
			b.statementDiagnostics = append(b.statementDiagnostics, diagbuild.Block(b.statement.filename, max(b.statement.line, 1),
				problem.Code, problem.Severity, fmt.Sprintf("the body of function %s: %s", signature.Name, problem.Message)))
			return nil
		}
		analyses = append(analyses, analysis)
	}
	return analyses
}

// guardBody calls work, which reads a function body through the dialect, under a panic
// guard. A recovered panic is reported as a Q070 error on the statement being applied.
//
// Takes signature (*sqlmodel.Function) which is the function whose body is read.
// Takes doing (string) which says what work does, such as "parsing".
// Takes work (func() error) which reads the body.
//
// Returns error which is work's error, or the recovered panic matching fault.ErrPanic.
func (b *catalogueBuilder) guardBody(ctx context.Context, signature *sqlmodel.Function, doing string, work func() error) error {
	err := panicguard.Run(ctx, "catalogue: "+doing+" a function body", work)
	if errors.Is(err, fault.ErrPanic) {
		b.statementDiagnostics = append(b.statementDiagnostics, diagbuild.Block(b.statement.filename, max(b.statement.line, 1),
			diag.CodeRecoveredPanic, diag.SeverityError,
			fmt.Sprintf("%s the body of function %s: %v", doing, signature.Name, err)))
	}
	return err
}

// logBodyFallback logs, at the internal level, that a function body is classified by a
// scan of its text because the dialect could not parse or analyse it. A recovered panic
// is not logged again, since its stack was logged where it was recovered.
//
// Takes message (string) which says what degraded.
// Takes signature (*sqlmodel.Function) which is the function.
// Takes err (error) which is why.
func (*catalogueBuilder) logBodyFallback(ctx context.Context, message string, signature *sqlmodel.Function, err error) {
	if errors.Is(err, fault.ErrPanic) {
		return
	}
	_, logger := logging.From(ctx)
	logger.Log(ctx, logging.LevelInternal, message,
		slog.String("function", signature.Name),
		logging.ErrAttr(err),
	)
}

// recordBodyCalls records the functions an analysed body calls, in any of its statements,
// and the table-valued functions it reads as FROM items, and warns when the body nests
// past the depth the collection follows.
//
// Takes signature (*sqlmodel.Function) which is the function whose body was analysed.
// Takes analyses ([]*ast.RawQueryAnalysis) which hold the analyses of its statements.
func (b *catalogueBuilder) recordBodyCalls(signature *sqlmodel.Function, analyses []*ast.RawQueryAnalysis) {
	called := make(map[string]struct{})
	tables := make(map[string]struct{})
	limited := false
	for _, analysis := range analyses {
		collected := collectFunctionCallsWithinLimit(analysis)
		for _, name := range collected.functions {
			called[name] = struct{}{}
		}
		for _, name := range collected.tables {
			tables[name] = struct{}{}
		}
		limited = limited || collected.limited
	}
	b.calledFunctions[signature] = sortedNames(called)
	b.calledTableFunctions[signature] = sortedNames(tables)
	if !limited {
		return
	}
	b.statementDiagnostics = append(b.statementDiagnostics, diagbuild.Block(b.statement.filename, max(b.statement.line, 1),
		diag.CodeDepthLimit, diag.SeverityWarning,
		fmt.Sprintf("the body of function %s nests more deeply than the analysis follows, so a function it calls past "+
			"the limit cannot decide whether it changes data", signature.Name)))
}

// inferBodyReturnType gives a function the type of its body's single output column, when
// the body returns exactly one.
//
// Takes signature (*sqlmodel.Function) which receives the return type.
// Takes rawAnalysis (*ast.RawQueryAnalysis) which is the body's analysis.
func (b *catalogueBuilder) inferBodyReturnType(
	ctx context.Context,
	signature *sqlmodel.Function,
	rawAnalysis *ast.RawQueryAnalysis,
) {
	typing := resolve.NewCatalogueResolver(b.bound, b.catalogue).ForQuery()
	outputColumns := typing.TypeRelation(ctx, rawAnalysis, typing.NewRootScope(resolve.ScopeKindQuery), nil).Projection.Columns
	if len(outputColumns) == 1 {
		signature.ReturnType = outputColumns[0].SQLType
	}
}

// applyDropFunction removes routines matching the requested name and argument types.
//
// A DROP that identifies a routine kind requires a single visible overload. A name-only
// mutation can remove all matching overloads in the first matching schema. Argument types
// resolve against catalogue enums, composites and domains.
//
// Takes mutation (*ast.DropFunction) which identifies the routine to drop.
//
// Returns error for an empty name, an ambiguous routine or a missing target without IF
// EXISTS.
func (b *catalogueBuilder) applyDropFunction(mutation *ast.DropFunction) error {
	if mutation.Name.Name == "" {
		return refused(errMalformedMutation, "DROP FUNCTION mutation missing function signature")
	}
	for index := range mutation.Arguments {
		mutation.Arguments[index].Type = b.resolveNestedTypeName(mutation.Arguments[index].Type, 0)
	}
	if mutation.Routine != ast.RoutineByName {
		return b.dropRoutine(mutation)
	}
	functionName := b.key(mutation.Name.Name)
	dropped := func(overload *sqlmodel.Function) bool {
		if overload == nil || !b.sameName(overload.Name, mutation.Name.Name) {
			return false
		}
		return len(mutation.Arguments) == 0 || resolve.ArgumentTypesMatch(overload.Arguments, mutation.Arguments)
	}
	schema := b.schemaHolding(mutation.Name.Schema, func(candidate *sqlmodel.Schema) bool {
		return slices.ContainsFunc(candidate.Functions[functionName], dropped)
	})
	if schema == nil {
		return missingDropTarget(mutation.IfExists, "function %s not found in schema %s", mutation.Name.Name, b.searchedSchemas(mutation.Name.Schema))
	}
	remaining := slices.DeleteFunc(slices.Clone(schema.Functions[functionName]), dropped)
	if len(remaining) == 0 {
		delete(schema.Functions, functionName)
	} else {
		schema.Functions[functionName] = remaining
	}
	return nil
}

// applyCreateExtension registers the extension and copies its functions into the
// catalogue under dialect-normalised names.
//
// Each run owns its function definitions.
//
// Takes extension (*ast.CreateExtension) which holds the extension name.
//
// Returns error (always nil).
func (b *catalogueBuilder) applyCreateExtension(extension *ast.CreateExtension) error {
	if _, already := b.catalogue.Extensions[extension.Name]; already {
		return nil
	}
	b.catalogue.Extensions[extension.Name] = struct{}{}

	if loader := b.bound.ExtensionLoader; loader != nil {
		if functions := loader.LoadExtensionFunctions(extension.Name); len(functions) > 0 {
			schema := b.resolveSchema(extension.InstallSchema)
			loaded := extensionFunctions{schema: schema, functions: nil}
			for _, function := range functions {
				if function == nil {
					continue
				}
				key := b.key(function.Name)
				clone := cloneFunction(function)
				schema.Functions[key] = append(schema.Functions[key], clone)
				loaded.functions = append(loaded.functions, clone)
			}
			if b.extensionFunctions == nil {
				b.extensionFunctions = make(map[string]extensionFunctions)
			}
			b.extensionFunctions[extension.Name] = loaded
		}
	}

	return nil
}

// applyDropExtension unloads an extension, with the functions it added and the operators
// it provides, as DROP EXTENSION does. A view calling one of its functions holds on to
// it, so the drop is refused unless it says CASCADE, which drops the view too.
//
// Takes extension (*ast.DropExtension) which names the extension.
//
// Returns error when the extension is not loaded and the statement did not say IF EXISTS,
// or a view calls one of its functions and the statement did not say CASCADE.
func (b *catalogueBuilder) applyDropExtension(extension *ast.DropExtension) error {
	name, loaded := b.loadedExtension(extension.Name)
	if !loaded {
		if extension.IfExists {
			return nil
		}
		return unknownObject("extension %s not found", extension.Name)
	}
	provided := b.extensionFunctions[name]
	if views := b.viewsCalling(provided.functions); len(views) > 0 {
		if !extension.Cascade {
			return fmt.Errorf("cannot drop extension %s because view %s calls a function it provides. Drop the view first "+
				"or write CASCADE", extension.Name, views[0].Name)
		}
		b.dropViewsCascading(views)
	}
	for _, function := range provided.functions {
		key := b.key(function.Name)
		remaining := slices.DeleteFunc(slices.Clone(provided.schema.Functions[key]), func(held *sqlmodel.Function) bool { return held == function })
		if len(remaining) == 0 {
			delete(provided.schema.Functions, key)
		} else {
			provided.schema.Functions[key] = remaining
		}
	}
	delete(b.extensionFunctions, name)
	delete(b.catalogue.Extensions, name)
	return nil
}

// loadedExtension finds the name a loaded extension is filed under, compared as the
// dialect compares names.
//
// Takes name (string) which is the extension's name.
//
// Returns string which is the name the catalogue files it under.
// Returns bool which is false when no extension of the name is loaded.
func (b *catalogueBuilder) loadedExtension(name string) (string, bool) {
	for loaded := range b.catalogue.Extensions {
		if b.sameName(loaded, name) {
			return loaded, true
		}
	}
	return "", false
}

// viewsCalling lists the views the catalogue holds that call one of the given functions,
// by name, ordered by schema and name so a refusal always names the same view.
//
// Takes functions ([]*sqlmodel.Function) which are the functions.
//
// Returns []*sqlmodel.View which holds the views.
func (b *catalogueBuilder) viewsCalling(functions []*sqlmodel.Function) []*sqlmodel.View {
	if len(functions) == 0 {
		return nil
	}
	var views []*sqlmodel.View
	for view, calls := range b.viewCalls {
		if !b.holdsView(view) {
			delete(b.viewCalls, view)
			continue
		}
		if slices.ContainsFunc(functions, func(function *sqlmodel.Function) bool {
			return slices.ContainsFunc(calls, func(call string) bool { return b.sameName(call, function.Name) })
		}) {
			views = append(views, view)
		}
	}
	slices.SortFunc(views, func(left, right *sqlmodel.View) int {
		return cmp.Or(cmp.Compare(left.Schema, right.Schema), cmp.Compare(left.Name, right.Name))
	})
	return views
}

// extensionFunctions are the functions loading an extension added to a schema.
type extensionFunctions struct {
	// schema is the schema the functions were added to.
	schema *sqlmodel.Schema

	// functions holds the functions, as the schema holds them.
	functions []*sqlmodel.Function
}

// analysedAsStatement reports whether the dialect recognised a body as a statement it
// reads or writes with, meaning one with output columns, a data change, an insert target
// or a relation.
//
// A body that is a bare expression, such as the single RETURN expression of a MySQL
// function, gives an empty analysis and is classified by a scan of its text.
//
// Takes analysis (*ast.RawQueryAnalysis) which is the dialect's analysis of the body.
//
// Returns bool which is true when the analysis describes a statement.
func analysedAsStatement(analysis *ast.RawQueryAnalysis) bool {
	return len(analysis.OutputColumns) > 0 || analysis.DataChange != 0 || analysis.InsertTable != "" ||
		len(analysis.FromTables) > 0
}

// leadingRequiredArguments returns the count of leading arguments without a default,
// which the catalogue records as a created function's minimum when its DDL declares none.
// Optional arguments must trail the required ones, so the first optional argument marks
// the minimum, and a list with no optional arguments requires all of them.
//
// Takes arguments ([]sqlmodel.FunctionArgument) which are the declared arguments.
//
// Returns int which is the count of leading required arguments.
func leadingRequiredArguments(arguments []sqlmodel.FunctionArgument) int {
	for index := range arguments {
		if arguments[index].IsOptional {
			return index
		}
	}
	return len(arguments)
}

// syntheticTableReturnTypeName builds a deterministic, unique composite-type name for a
// function's inline RETURNS TABLE columns, distinguishing overloads by encoding the
// parameter type list.
//
// The argument type EngineName plus Category together disambiguate same-schema overloads
// whose only difference is category (e.g. text vs text[] when both share EngineName
// "text" after upstream coercion).
//
// Takes signature (*sqlmodel.Function) which provides the name and arguments.
//
// Returns string which is the deterministic composite-type name.
func syntheticTableReturnTypeName(signature *sqlmodel.Function) string {
	var builder strings.Builder
	builder.WriteString("__sgl_udf_")
	builder.WriteString(signature.Name)
	builder.WriteString("__")
	for index := range signature.Arguments {
		argument := &signature.Arguments[index]
		if index > 0 {
			builder.WriteByte('_')
		}
		if argument.Type.EngineName != "" {
			builder.WriteString(argument.Type.EngineName)
		} else {
			builder.WriteString("unknown")
		}
		builder.WriteString("_c")
		builder.WriteString(strconv.Itoa(int(argument.Type.Category)))
	}
	builder.WriteString("__row")
	return builder.String()
}

// atStatementStart reports whether a token starts a statement in a body. It does when it
// comes first, after a semicolon, after a label written <<label>>, or after a word that
// opens a block, a branch or the body of a loop.
//
// Takes tokens ([]sqllex.Token) which are the body's significant tokens.
// Takes index (int) which is the token's position.
//
// Returns bool which is true at the start of a statement.
func atStatementStart(tokens []sqllex.Token, index int) bool {
	if index == 0 {
		return true
	}
	previous := tokens[index-1].Raw
	if previous == ";" || (previous == ">" && index >= 2 && tokens[index-2].Raw == ">") {
		return true
	}
	return followsWord(tokens, index, statementOpeners)
}

// followsWord reports whether a token follows one of a set of words.
//
// Takes tokens ([]sqllex.Token) which are the body's significant tokens.
// Takes index (int) which is the token's position.
// Takes words (map[string]struct{}) which holds the words, in lower case.
//
// Returns bool which is true when the token before it is one of the words.
func followsWord(tokens []sqllex.Token, index int, words map[string]struct{}) bool {
	if index == 0 || tokens[index-1].Kind != sqllex.KindWord {
		return false
	}
	_, follows := words[strings.ToLower(tokens[index-1].Raw)]
	return follows
}

// isNameToken reports whether a token can be part of a function name, meaning whether it
// is a word or a quoted identifier.
//
// Takes token (sqllex.Token) which is the token.
//
// Returns bool which is true for a name.
func isNameToken(token sqllex.Token) bool {
	return token.Kind == sqllex.KindWord || token.Kind == sqllex.KindQuotedIdentifier
}

// wordOperatorsOf returns the operators of a dialect's filter syntax that are spelt as a
// single word, such as ILIKE, in lower case.
//
// Takes operators ([]string) which are the dialect's further comparison operators.
//
// Returns map[string]struct{} which holds the word operators.
func wordOperatorsOf(operators []string) map[string]struct{} {
	words := make(map[string]struct{}, len(operators))
	for _, operator := range operators {
		if isWord(operator) {
			words[strings.ToLower(operator)] = struct{}{}
		}
	}
	return words
}

// isWord reports whether text is a single word of letters and underscores.
//
// Takes text (string) which is the operator's spelling.
//
// Returns bool which is true for a non-empty word.
func isWord(text string) bool {
	if text == "" {
		return false
	}
	for _, character := range text {
		if !unicode.IsLetter(character) && character != '_' {
			return false
		}
	}
	return true
}

// quotedIdentifierText returns the name a quoted identifier spells, the text between its
// quotes with each doubled quote read as one. A bracketed identifier closes at its first
// ']', so it holds no doubled quote and its text is returned as written.
//
// Takes raw (string) which is the identifier with its quotes, at least two bytes long.
//
// Returns string which is the name.
func quotedIdentifierText(raw string) string {
	inner := raw[1 : len(raw)-1]
	if raw[0] == '[' {
		return inner
	}
	quote := raw[:1]
	return strings.ReplaceAll(inner, quote+quote, quote)
}
