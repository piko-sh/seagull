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
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/directive"
	"seagull.sh/seagull/internal/directive/syntax"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

// catalogueBuilder builds or updates a catalogue by replaying DDL in source order.
type catalogueBuilder struct {
	// arrayAliases maps exceptional array names to their elements in each schema.
	arrayAliases map[*sqlmodel.Schema]map[string]arrayOwner

	// procedureInputs holds the identity arguments of procedures whose CALL slots include
	// OUT.
	procedureInputs map[*sqlmodel.Function][]sqlmodel.FunctionArgument

	// engine holds the dialect used for parsing and DDL interpretation.
	engine dialect.DialectPort

	// bound holds the same ports and metadata for each stored query typed during replay.
	bound *dialect.AnalysisDialect

	// rules is how the dialect names unnamed constraints and indexes, read once from its
	// Info.
	rules dialect.SchemaRules

	// catalogue holds the schema state being built up by replaying mutations.
	catalogue *sqlmodel.Catalogue

	// calledFunctions maps each catalogue function to the names called by its body for
	// data-access analysis.
	calledFunctions map[*sqlmodel.Function][]string

	// calledTableFunctions maps each catalogue function whose body was analysed to the names
	// of the table-valued functions the body reads as FROM items.
	calledTableFunctions map[*sqlmodel.Function][]string

	// prefixes holds the directive prefixes recognised in migration comments.
	prefixes namespace.Set

	// columnOverrides holds the configured type overrides that name a column, read once.
	// Each is set on its column before each view is analysed, so the view's columns carry
	// them.
	columnOverrides []configuredColumnOverride

	// pendingColumnDirectives holds the column directives of the migration being applied,
	// read once. They are set on the columns that exist before each view is analysed, and
	// reported once the whole migration is applied.
	pendingColumnDirectives []columnDirective

	// domainComments tracks declarations and search paths in the same session.
	domainComments domainCommentScope

	// statementDiagnostics collects the diagnostics found while applying the current
	// statement's mutations, such as an unknown function in a view.
	statementDiagnostics []diag.SourceError

	// partitionParents maps each partition the migrations create or attach to the table it
	// partitions.
	partitionParents map[*sqlmodel.Table]*sqlmodel.Table

	// inheritances records which tables inherit the columns of which, so a change to a
	// parent's columns reaches its children.
	inheritances []inheritance

	// viewReads holds, for each view created from an analysed definition, the tables and
	// views it reads, each by its schema and name, so renaming, moving or dropping one
	// reaches the view as the engine's Info.ViewsOnRename and Info.ViewsOnDrop say.
	viewReads map[*sqlmodel.View]map[relationName]struct{}

	// followingViews holds, in the order they were created, the views of an engine whose
	// Info lists ViewsFollowTheirTables, with the definitions their columns are derived from
	// again after each later change to a table or view.
	followingViews followingViewIndex

	// brokenViews holds views waiting for a dropped or renamed relation to return.
	brokenViews map[*sqlmodel.View]struct{}

	// implicitIndexes holds, for each table, the names of the indexes MySQL created for its
	// foreign keys, which a later index on the same leading columns replaces.
	implicitIndexes map[*sqlmodel.Table][]string

	// declaredNames holds, for each SQLite table, the names its definitions give keys and
	// column attributes, which decide what DROP CONSTRAINT does with a name.
	declaredNames map[*sqlmodel.Table]*declaredNames

	// extensionFunctions holds, for each loaded extension that added functions, the
	// functions it added, which dropping the extension removes, or is nil until one does.
	extensionFunctions map[string]extensionFunctions

	// viewCalls holds, for each view created from an analysed definition, the names of the
	// functions it calls, which hold on to an extension providing them.
	viewCalls map[*sqlmodel.View][]string

	// tableParts tracks a table's data-skipping indexes, projections and named constraints
	// that have no other catalogue representation.
	tableParts map[*sqlmodel.Table]*tableParts

	// localColumns holds, for each table that inherits columns, the keys of the columns it
	// declares itself, which a parent's DROP COLUMN leaves in place.
	localColumns map[*sqlmodel.Table]map[string]struct{}

	// statement locates the statement being applied, for its diagnostics.
	statement statementSite

	// searchPaths tracks the search path the migrations replay with.
	searchPaths searchPaths

	// lexicon is how the dialect writes SQL, read once from its Info.
	lexicon syntax.Lexicon

	// info describes the dialect, read once so a statement, view or function reads its facts
	// without asking the dialect again.
	info dialect.Info

	// withoutOrigins leaves every object's migration origin empty, as a schema replayed from
	// DDL that is not a migration has none.
	withoutOrigins bool

	// external marks tables, views and enums created during analysis-only DDL replay.
	external bool

	// adopting lets external DDL mark matching live objects as external.
	adopting bool

	// hasRecordUsers avoids scanning stored types on relation changes until a row type has
	// been used.
	hasRecordUsers bool
}

var (
	// noOpMutations enumerates the mutation kinds the catalogue builder deliberately
	// ignores.
	//
	// Their effects are not represented in the catalogue, including any schema changes made
	// by the listed column, query, attach, detach or restore operations.
	noOpMutations = [...]ast.MutationKind{
		ast.MutationCreateTrigger,
		ast.MutationDropTrigger,
		ast.MutationAsyncDataUpdate,
		ast.MutationAsyncDataDelete,
		ast.MutationCreateDictionary,
		ast.MutationDropDictionary,
		ast.MutationAlterTableMaterializeProjection,
		ast.MutationAlterTableMaterializeIndex,
		ast.MutationAlterTableAddStatistics,
		ast.MutationAlterTableDropStatistics,
		ast.MutationAlterTableMaterializeStatistics,
		ast.MutationAlterTableModifyStatistics,
		ast.MutationAlterTableMaterializeColumn,
		ast.MutationAlterTableModifyColumn,
		ast.MutationAlterTableModifyQuery,
		ast.MutationAlterTableModifyRefresh,
		ast.MutationAlterTablePartition,
		ast.MutationCreateUser,
		ast.MutationAlterUser,
		ast.MutationDropUser,
		ast.MutationCreateRole,
		ast.MutationAlterRole,
		ast.MutationDropRole,
		ast.MutationCreatePolicy,
		ast.MutationAlterPolicy,
		ast.MutationDropPolicy,
		ast.MutationCreateQuota,
		ast.MutationAlterQuota,
		ast.MutationDropQuota,
		ast.MutationCreateSettingsProfile,
		ast.MutationAlterSettingsProfile,
		ast.MutationDropSettingsProfile,
		ast.MutationGrantManagement,
		ast.MutationAttachTable,
		ast.MutationDetachTable,
		ast.MutationBackup,
		ast.MutationRestore,
		ast.MutationKillQuery,
		ast.MutationKillMutation,
	}
)

// newReplayBuilder starts a catalogue with the dialect's default schema when configured.
//
// Takes bound (*dialect.AnalysisDialect) which supplies metadata and interprets DDL.
// Takes prefixes (namespace.Set) which names the directive prefixes recognised in
// migration comments.
//
// Returns *catalogueBuilder which is ready to apply migration mutations.
func newReplayBuilder(bound *dialect.AnalysisDialect, prefixes namespace.Set) *catalogueBuilder {
	info := bound.Info()
	searchPath := make([]string, 0, len(info.SchemaSearchPath))
	for _, entry := range info.SchemaSearchPath {
		searchPath = append(searchPath, info.Identifiers.Fold(entry, false))
	}
	defaultSchema := ""
	if len(searchPath) > 0 {
		defaultSchema = searchPath[0]
	}

	catalogue := &sqlmodel.Catalogue{
		TypeDeclarations:  nil,
		FieldDeclarations: nil,
		Schemas:           make(map[string]*sqlmodel.Schema),
		DefaultSchema:     defaultSchema,
		SearchPath:        searchPath,
		Identifiers:       info.Identifiers,
		Extensions:        make(map[string]struct{}),
	}

	if defaultSchema != "" {
		catalogue.Schemas[catalogue.Key(defaultSchema)] = newEmptySchema(defaultSchema)
	}

	return newReplayBuilderForCatalogue(bound, prefixes, catalogue, &info)
}

// newReplayBuilderForCatalogue creates a builder that replays DDL into an existing
// catalogue in place.
//
// Takes bound (*dialect.AnalysisDialect) which supplies metadata and interprets DDL.
// Takes prefixes (namespace.Set) which names the directive prefixes recognised in
// migration comments.
// Takes catalogue (*sqlmodel.Catalogue) which receives subsequent mutations.
// Takes info (*dialect.Info) which holds the dialect metadata.
//
// Returns *catalogueBuilder which is ready to apply DDL mutations.
func newReplayBuilderForCatalogue(
	bound *dialect.AnalysisDialect,
	prefixes namespace.Set,
	catalogue *sqlmodel.Catalogue,
	info *dialect.Info,
) *catalogueBuilder {
	return &catalogueBuilder{
		hasRecordUsers:          false,
		arrayAliases:            nil,
		engine:                  bound.Dialect,
		bound:                   bound,
		catalogue:               catalogue,
		calledFunctions:         make(map[*sqlmodel.Function][]string),
		calledTableFunctions:    make(map[*sqlmodel.Function][]string),
		prefixes:                prefixes,
		columnOverrides:         nil,
		pendingColumnDirectives: nil,
		statementDiagnostics:    nil,
		partitionParents:        make(map[*sqlmodel.Table]*sqlmodel.Table),
		inheritances:            nil,
		localColumns:            make(map[*sqlmodel.Table]map[string]struct{}),
		statement:               statementSite{filename: "", line: 0},
		searchPaths:             newSearchPaths(catalogue.SearchPath),
		followingViews:          followingViewIndex{},
		brokenViews:             nil,
		viewReads:               nil,
		lexicon:                 syntax.Lexicon{LinePrefix: info.Comments.LinePrefix, Rules: info.Lexical},
		implicitIndexes:         make(map[*sqlmodel.Table][]string),
		declaredNames:           make(map[*sqlmodel.Table]*declaredNames),
		tableParts:              nil,
		extensionFunctions:      nil,
		viewCalls:               nil,
		rules:                   schemaRules(info),
		withoutOrigins:          false,
		external:                false,
		adopting:                false,
		domainComments:          domainCommentScope{},
		procedureInputs:         nil,
		info:                    *info,
	}
}

// schemaRules returns the naming rules a dialect's Info gives, or the rules of an engine
// that names nothing when it gives none.
//
// Takes info (*dialect.Info) which describes the dialect.
//
// Returns dialect.SchemaRules which names unnamed constraints and indexes.
func schemaRules(info *dialect.Info) dialect.SchemaRules {
	if info.SchemaRules == nil {
		return dialect.UnnamedSchemaRules{}
	}
	return info.SchemaRules
}

// ApplyMigration parses and applies a SQL file to the catalogue.
//
// A dialect panic while parsing or applying a statement produces Q070. A panic while
// applying a statement is reported on that statement's line.
//
// Takes filename (string) which identifies the migration file for diagnostic messages.
// Takes content ([]byte) which holds the raw SQL content of the migration.
// Takes migrationIndex (int) which specifies the ordinal position of this migration in
// the sequence.
//
// Returns []diag.SourceError which holds any source-mapped diagnostics from parsing or
// applying the migration.
// Returns error when the context is cancelled before the migration is fully applied,
// wrapping the context's cause.
func (b *catalogueBuilder) ApplyMigration(
	ctx context.Context,
	filename string,
	content []byte,
	migrationIndex int,
) (diagnostics []diag.SourceError, err error) {
	ctx, end := observe.From(ctx).Start(ctx, observe.StageCatalogueMigration)
	defer func() { end(err) }()

	text := string(content)
	parsed, parseError := panicguard.RunValue(ctx, "catalogue: parse migration", func() (parsedMigration, error) {
		return b.parseMigration(ctx, text, filename)
	})
	if cause := context.Cause(ctx); cause != nil {
		return nil, fmt.Errorf("applying migration %s: %w", filename, cause)
	}
	if parseError != nil {
		return append(parsed.problems, diagbuild.Failure(filename, text, 1, "failed to parse migration", parseError)), nil
	}

	origin := sqlmodel.MigrationOrigin{
		Filename:  filename,
		Index:     migrationIndex,
		Statement: 0,
	}

	directives := parsed.directives
	columnDirectives := b.readColumnDirectives(directives.ColumnOverrides, filename)
	b.pendingColumnDirectives = columnDirectives
	b.beginMigration()
	source := migrationSource{text: text, filename: filename}
	diagnostics = b.applyStatements(ctx, parsed.statements, origin, directives.ReadOnlyOverrides, source)
	b.endMigration()
	b.pendingColumnDirectives = nil
	if cause := context.Cause(ctx); cause != nil {
		return diagnostics, fmt.Errorf("applying migration %s: %w", filename, cause)
	}
	diagnostics = append(diagnostics, b.applyMigrationColumnOverrides(columnDirectives, filename)...)
	diagnostics = append(diagnostics, parsed.problems...)
	diagnostics = append(diagnostics, migrationConsistencyWarnings(directives, filename, b.lexicon.LinePrefix, b.prefixes)...)
	if !b.external {
		control := transactionControlErrors(parsed, source)
		diagnostics = append(diagnostics, b.transactionWarnings(ctx, parsed, source)...)
		diagnostics = append(diagnostics, control...)
	}

	return diagnostics, nil
}

// Catalogue returns the built catalogue, each partition naming the table it partitions.
//
// Returns *sqlmodel.Catalogue which holds the accumulated schema state.
func (b *catalogueBuilder) Catalogue() *sqlmodel.Catalogue {
	b.namePartitionParents()
	foldNullableOverrides(b.catalogue)
	return b.catalogue
}

// foldNullableOverrides applies declared nullability to each catalogue column, including
// after an ALTER.
//
// Outer joins can still make a query's projected column nullable.
//
// Takes catalogue (*sqlmodel.Catalogue) which is changed in place.
func foldNullableOverrides(catalogue *sqlmodel.Catalogue) {
	for _, schema := range catalogue.Schemas {
		for _, table := range schema.Tables {
			foldColumnOverrides(table.Columns)
		}
		for _, view := range schema.Views {
			foldColumnOverrides(view.Columns)
		}
	}
}

// foldColumnOverrides applies foldNullableOverrides to one relation's columns.
//
// Takes columns ([]sqlmodel.Column) which are changed in place.
func foldColumnOverrides(columns []sqlmodel.Column) {
	for index := range columns {
		if columns[index].NullableOverride != nil {
			columns[index].Nullable = *columns[index].NullableOverride
		}
	}
}

// transactionWarnings warns when a migration of more than one statement must run outside
// a transaction, because a directive asks for it or a statement cannot run inside one,
// since the whole migration then runs without one and is not atomic.
//
// The dialect's RequiresNoTransaction predicate reads the significant tokens of each
// statement from the tokens the migration was read with once. A panic in the predicate is
// recovered and reported as a Q070 error.
//
// Takes parsed (parsedMigration) which holds the migration's statements, tokens and
// directives.
// Takes source (migrationSource) which holds the migration's text and filename.
//
// Returns []diag.SourceError which holds the warning or the error, or nil.
func (b *catalogueBuilder) transactionWarnings(ctx context.Context, parsed parsedMigration, source migrationSource) []diag.SourceError {
	if len(parsed.statements) < 2 {
		return nil
	}
	required, err := panicguard.RunValue(ctx, "catalogue: check whether the migration must run outside a transaction", func() (bool, error) {
		return parsed.directives.NoTransaction || parsed.tokens.First(b.lexicon.Rules.RequiresNoTransaction) >= 0, nil
	})
	if err != nil {
		return []diag.SourceError{diagbuild.Failure(source.filename, source.text, 1, "failed to check whether the migration must run outside a transaction", err)}
	}
	if !required {
		return nil
	}
	return []diag.SourceError{diagbuild.Block(
		source.filename,
		1,
		diag.CodeMigrationMixedTransaction,
		diag.SeverityWarning,
		"migration mixes a non-transactional statement ("+b.prefixes.Qualify(directive.RoleMigration)+"(no_transaction: true) "+
			"or an auto-detected statement such as CREATE INDEX CONCURRENTLY) with other statements; "+
			"the whole migration runs without a transaction and is not atomic, so move the "+
			"non-transactional statement into its own migration file",
	)}
}

// parseMigration reads a migration's tokens once, its directive comments from them, and
// parses its statements with the dialect.
//
// Takes text (string) which is the migration's SQL.
// Takes filename (string) which names the migration in the directives' diagnostics.
//
// Returns parsedMigration which holds the statements, tokens and directives, and what is
// wrong with the directives, and the directives are read even when the statements do not
// parse.
// Returns error when the dialect cannot parse the migration.
func (b *catalogueBuilder) parseMigration(ctx context.Context, text, filename string) (parsedMigration, error) {
	scan := syntax.ScanTokens(b.lexicon.Rules, text)
	directives, problems := syntax.ParseMigrationTokens(text, scan, b.lexicon, b.prefixes, filename)
	parsed := parsedMigration{statements: nil, tokens: nil, problems: problems, directives: directives}
	statements, err := b.engine.ParseStatements(ctx, text)
	if err != nil {
		return parsed, err
	}
	parsed.tokens = migrationStatementTokens(scan.Tokens, statements)
	parsed.statements = statements
	return parsed, nil
}

// applySeed adds the seed's custom functions to the catalogue and keeps its column
// overrides for the views the migrations create.
//
// Takes seed (Seed) which holds the custom functions and column overrides.
func (b *catalogueBuilder) applySeed(seed Seed) {
	MergeCustomFunctions(b.catalogue, b.engine, seed.CustomFunctions)
	b.columnOverrides = readConfiguredColumnOverrides(seed.ColumnOverrides)
}

// resolveCustomColumnType resolves unknown column types against catalogue definitions,
// the column's own type and every type nested in it, such as a list's elements, a map's
// keys and values, a struct's fields and a union's members.
//
// It honours schemas and the search path. Domains contribute their underlying type and
// nullability constraints.
//
// Takes column (*sqlmodel.Column) which holds the column whose type to resolve.
func (b *catalogueBuilder) resolveCustomColumnType(column *sqlmodel.Column) {
	b.resolveColumnTypeName(column)
	column.SQLType = b.resolveNestedTypeNames(column.SQLType)
}

// resolveNestedTypeNames resolves the unknown types nested in a type against the
// catalogue's enums, composite types and domains, leaving each nested type's nullability
// as declared. The nested types are copied, so a type shared with another column or the
// mutation that declared it is not changed.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
//
// Returns sqlmodel.SQLType which is the type with its nested types resolved.
func (b *catalogueBuilder) resolveNestedTypeNames(sqlType sqlmodel.SQLType) sqlmodel.SQLType {
	return b.resolveNestedTypeNamesAt(sqlType, 0)
}

// resolveNestedTypeNamesAt resolves the unknown types nested in a type that is itself
// nested depth levels deep, going no deeper than sqlmodel.MaxTypeDepth levels.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
// Takes depth (int) which is how deeply the type is nested.
//
// Returns sqlmodel.SQLType which is the type with its nested types resolved.
func (b *catalogueBuilder) resolveNestedTypeNamesAt(sqlType sqlmodel.SQLType, depth int) sqlmodel.SQLType {
	if depth+1 >= sqlmodel.MaxTypeDepth {
		return sqlType
	}
	if sqlType.ElementType != nil {
		sqlType.ElementType = new(b.resolveNestedTypeName(*sqlType.ElementType, depth+1))
	}
	if sqlType.KeyType != nil {
		sqlType.KeyType = new(b.resolveNestedTypeName(*sqlType.KeyType, depth+1))
	}
	if len(sqlType.StructFields) > 0 {
		fields := slices.Clone(sqlType.StructFields)
		for index := range fields {
			fields[index].SQLType = b.resolveNestedTypeName(fields[index].SQLType, depth+1)
		}
		sqlType.StructFields = fields
	}
	if len(sqlType.UnionMembers) > 0 {
		members := slices.Clone(sqlType.UnionMembers)
		for index := range members {
			members[index].SQLType = b.resolveNestedTypeName(members[index].SQLType, depth+1)
		}
		sqlType.UnionMembers = members
	}
	return sqlType
}

// resolveNestedTypeName resolves a type nested in another, and the types nested in it,
// keeping its nullability as declared.
//
// Takes sqlType (sqlmodel.SQLType) which is the nested type.
// Takes depth (int) which is how deeply it is nested.
//
// Returns sqlmodel.SQLType which is the resolved type.
func (b *catalogueBuilder) resolveNestedTypeName(sqlType sqlmodel.SQLType, depth int) sqlmodel.SQLType {
	if sqlType.Category == sqlmodel.TypeCategoryUnknown && sqlType.EngineName != "" {
		nullable := sqlType.Nullable
		sqlType = b.resolveNamedType(sqlType)
		sqlType.Nullable = nullable
	}
	return b.resolveNestedTypeNamesAt(sqlType, depth)
}

// resolveNamedType resolves a type by name against the catalogue's domains, enums and
// composite types, as sqlmodel.Catalogue.ResolveNamedType does, and copies the result so
// it shares no values, such as an enum's, with the type it names.
//
// Takes sqlType (sqlmodel.SQLType) which is the type to resolve.
//
// Returns sqlmodel.SQLType which is the resolved copy.
func (b *catalogueBuilder) resolveNamedType(sqlType sqlmodel.SQLType) sqlmodel.SQLType {
	resolved := b.info.DDL.StoredRecordTypes().ResolveNamedType(b.catalogue, sqlType)
	b.noteRecordUse(&resolved)
	return cloneSQLType(resolved)
}

// noteRecordUse enables dependency lookups once the catalogue refers to a named record.
//
// Takes value (*sqlmodel.SQLType) which is the resolved type to check.
func (b *catalogueBuilder) noteRecordUse(value *sqlmodel.SQLType) {
	if !b.hasRecordUsers && value.Category == sqlmodel.TypeCategoryComposite {
		b.hasRecordUsers = b.relationRowType(b.catalogue.LookupSchema(value.Schema), b.key(value.EngineName))
	}
}

// resolveColumnTypeName resolves a column's own type when it is unknown. A domain gives
// its underlying type, array dimensions and NOT NULL constraint, and an enum or composite
// type its own type.
//
// Takes column (*sqlmodel.Column) which holds the column whose type to resolve.
func (b *catalogueBuilder) resolveColumnTypeName(column *sqlmodel.Column) {
	if column.SQLType.Category != sqlmodel.TypeCategoryUnknown || column.SQLType.EngineName == "" {
		return
	}
	if domain := b.info.DDL.StoredRecordTypes().LookupDomain(b.catalogue, column.SQLType.Schema, column.SQLType.EngineName); domain != nil {
		if domain.NotNull && column.ArrayDimensions == 0 {
			column.Nullable = false
		}
		column.SQLType = cloneSQLType(domain.BaseType)
		column.ArrayDimensions += domain.ArrayDimensions
		column.IsArray = column.ArrayDimensions > 0
		return
	}
	column.SQLType = b.resolveNamedType(column.SQLType)
}

// key returns the key the catalogue files a canonical name under, following the dialect's
// identifier rules.
//
// Takes name (string) which is a canonical name.
//
// Returns string which is the map key.
func (b *catalogueBuilder) key(name string) string {
	return b.catalogue.Key(name)
}

// sameName reports whether two canonical names name the same object under the dialect's
// identifier rules.
//
// Takes left (string) which is the first name.
// Takes right (string) which is the second name.
//
// Returns bool which is true when the names match.
func (b *catalogueBuilder) sameName(left, right string) bool {
	return b.catalogue.Identifiers.Equal(left, right)
}

// resolveSchema returns the schema for the given name, creating it if it does not exist.
// An empty name is treated as the schema unqualified objects are created in, the first on
// the search path.
//
// Takes schemaName (string) which specifies the schema name to resolve.
//
// Returns *sqlmodel.Schema which is the resolved or newly created schema.
func (b *catalogueBuilder) resolveSchema(schemaName string) *sqlmodel.Schema {
	if schemaName == "" {
		schemaName = b.creationSchema()
	}
	schema, exists := b.catalogue.Schemas[b.key(schemaName)]
	if !exists {
		schema = newEmptySchema(schemaName)
		b.catalogue.Schemas[b.key(schemaName)] = schema
	}
	return schema
}

// findTable looks up a table by schema and name, returning an error if not found.
//
// An unqualified name is looked up along the search path. The lookup is read-only and
// never creates a schema.
//
// Takes schemaName (string) which specifies the schema to search in, or empty.
// Takes tableName (string) which specifies the table to find.
//
// Returns *sqlmodel.Table which is the found table.
// Returns error when the table does not exist.
func (b *catalogueBuilder) findTable(schemaName string, tableName string) (*sqlmodel.Table, error) {
	if table := b.catalogue.LookupTable(schemaName, tableName); table != nil {
		return table, nil
	}
	return nil, unknownObject(tableNotFoundFormat, tableName, b.searchedSchemas(schemaName))
}

// parsedMigration is a migration's text as the dialect parsed it, with what its directive
// comments say.
type parsedMigration struct {
	// statements are the migration's statements, in order.
	statements []ast.ParsedStatement

	// tokens are the migration's tokens under the dialect's lexical rules, read once for the
	// directives and the transaction check.
	tokens sqllex.StatementTokens

	// problems holds what is wrong with the migration's directive comments.
	problems []diag.SourceError

	// directives holds what the migration's directive comments say.
	directives syntax.MigrationDirectives
}

// migrationSource is the text of the migration being applied and the file it came from.
type migrationSource struct {
	// text is the migration's SQL.
	text string

	// filename identifies the migration file.
	filename string
}

// lineOf returns the 1-based line of a byte offset into the migration's text.
//
// Takes offset (int) which is the byte offset.
//
// Returns int which is the line.
func (source migrationSource) lineOf(offset int) int {
	offset = max(0, min(offset, len(source.text)))
	return 1 + strings.Count(source.text[:offset], "\n")
}

// migrationConsistencyWarnings reports the query headers and the directives with a
// foreign prefix that a migration holds.
//
// Takes directives (syntax.MigrationDirectives) which holds what the migration's
// directive comments say.
// Takes filename (string) which identifies the migration file.
// Takes linePrefix (string) which opens a directive comment in the dialect.
// Takes prefixes (namespace.Set) which names the directive prefixes to recognise.
//
// Returns []diag.SourceError which holds the warnings, or nil when there are none.
func migrationConsistencyWarnings(directives syntax.MigrationDirectives, filename, linePrefix string, prefixes namespace.Set) []diag.SourceError {
	diagnostics := make([]diag.SourceError, 0, len(directives.MisplacedQueryLines)+len(directives.Foreign))
	for _, lineNumber := range directives.MisplacedQueryLines {
		diagnostics = append(diagnostics, diagbuild.Block(
			filename,
			lineNumber,
			diag.CodeDirectiveWrongContext,
			diag.SeverityWarning,
			prefixes.Qualify(directive.RoleQuery)+" is a query directive and is ignored in a migration file; use "+
				prefixes.Qualify(directive.RoleMigration)+" for migration directives",
		))
	}

	errorBuilder := diagbuild.NewErrorBuilder(filename)
	for _, foreign := range directives.Foreign {
		span := diagbuild.TextSpan{Line: foreign.Line, Column: 1, EndLine: foreign.Line, EndColumn: 1}
		diagnostics = append(diagnostics, errorBuilder.ForeignPrefix(span, linePrefix, foreign.Name, foreign.Prefix))
	}
	return diagnostics
}

// newEmptySchema creates a new schema with all map fields initialised to empty maps.
//
// Takes name (string) which specifies the schema name.
//
// Returns *sqlmodel.Schema which is the initialised empty schema.
func newEmptySchema(name string) *sqlmodel.Schema {
	return &sqlmodel.Schema{
		Name:           name,
		Tables:         make(map[string]*sqlmodel.Table),
		Views:          make(map[string]*sqlmodel.View),
		Enums:          make(map[string]*sqlmodel.Enum),
		Functions:      make(map[string][]*sqlmodel.Function),
		CompositeTypes: make(map[string]*sqlmodel.CompositeType),
		RangeTypes:     nil,
		Sequences:      make(map[string]*sqlmodel.Sequence),
		Domains:        make(map[string]*sqlmodel.Domain),
	}
}

// transactionControlErrors reports a migration that writes its own BEGIN, COMMIT or
// ROLLBACK, which the migration runner refuses because it owns the transaction.
//
// Takes parsed (parsedMigration) which holds the migration's tokens and statements.
// Takes source (migrationSource) which holds the migration's filename.
//
// Returns []diag.SourceError which holds one error, or nil when no statement controls a
// transaction.
func transactionControlErrors(parsed parsedMigration, source migrationSource) []diag.SourceError {
	if parsed.tokens.First(sqllex.ControlsTransaction) < 0 {
		return nil
	}
	return []diag.SourceError{diagbuild.Block(
		source.filename,
		1,
		diag.CodeMigrationTransactionControl,
		diag.SeverityError,
		"migration writes BEGIN, COMMIT, ROLLBACK or another statement that controls a transaction, which the "+
			"migration runner owns and refuses. Remove the statement",
	)}
}

// migrationStatementTokens groups a file's significant tokens by parsed statement.
//
// Takes tokens ([]sqllex.Token) which holds the tokens from the complete migration file.
// Takes statements ([]ast.ParsedStatement) which identifies each parsed statement's
// source range.
//
// Returns sqllex.StatementTokens which groups significant tokens by statement.
func migrationStatementTokens(tokens []sqllex.Token, statements []ast.ParsedStatement) sqllex.StatementTokens {
	groups := make(sqllex.StatementTokens, len(statements))
	next := 0
	for i, statement := range statements {
		for next < len(tokens) && tokens[next].Start < statement.Location {
			next++
		}
		end := statement.Location + statement.Length
		var significant []sqllex.Token
		for ; next < len(tokens) && tokens[next].Start < end; next++ {
			if !tokens[next].Kind.IsNoise() {
				significant = append(significant, tokens[next])
			}
		}
		groups[i] = significant
	}
	return groups
}

// isPlainIdentifier reports whether a name is a letter or underscore followed by letters,
// digits and underscores, which an identifier may be written as unquoted.
//
// Takes name (string) which is the name.
//
// Returns bool which is true for a plain identifier.
func isPlainIdentifier(name string) bool {
	for index, character := range name {
		if character == '_' || unicode.IsLetter(character) || (index > 0 && unicode.IsDigit(character)) {
			continue
		}
		return false
	}
	return name != ""
}
