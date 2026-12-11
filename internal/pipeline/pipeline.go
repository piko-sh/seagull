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

package pipeline

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"slices"

	"seagull.sh/seagull/internal/analyse"
	cataloguebuilder "seagull.sh/seagull/internal/catalogue"
	"seagull.sh/seagull/internal/check"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/directive"
	"seagull.sh/seagull/internal/directive/syntax"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/logging"
	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/parallel"
	"seagull.sh/seagull/internal/preset"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlanalysis"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// logFieldPackage holds the structured log field name for the package being generated.
	logFieldPackage = "package"

	// DefaultMaxQueries is the default cap on the query blocks one generation analyses,
	// those that give no query included.
	DefaultMaxQueries = 100_000

	// DefaultMaxDiagnostics is the default cap on the diagnostics one run reports. The rest
	// are summarised in one Q066 diagnostic.
	DefaultMaxDiagnostics = 10_000

	// operationGenerate names a generation in a recovered panic.
	operationGenerate = "generation"

	// operationVet names a vet run in a recovered panic.
	operationVet = "vet"

	// operationCatalogue names a catalogue build in a recovered panic.
	operationCatalogue = "catalogue build"

	// buildingCatalogueFormat wraps errors returned while constructing the catalogue.
	buildingCatalogueFormat = "building catalogue: %w"
)

// AnalysisRequest supplies migration, query and external schema files.
type AnalysisRequest interface {
	// MigrationSource returns the migration files and their directory.
	//
	// Returns fs.FS which holds the migration files, or nil when the catalogue comes from a
	// schema source.
	// Returns string which is the slash-separated directory within it. Empty means the root.
	MigrationSource() (fs.FS, string)

	// QuerySource returns the query files and their directory.
	//
	// Returns fs.FS which holds the query files. Nil reads them from the migration files.
	// Returns string which is the slash-separated directory within it. Empty means the root.
	QuerySource() (fs.FS, string)

	// ExternalSchemaSource returns optional analysis-only DDL files and their path.
	//
	// Returns fs.FS which holds external schema files. A nil filesystem uses the migration
	// filesystem when a path is set.
	// Returns string which is the slash-separated file or directory path. An empty path
	// selects the supplied filesystem's root or disables external schemas when it is nil.
	ExternalSchemaSource() (fs.FS, string)
}

// Request supplies the SQL inputs and the destination package of a generation.
type Request interface {
	AnalysisRequest

	// PackageName returns the Go package name of the generated files.
	//
	// Returns string which is the package name. Only Generate needs it.
	PackageName() string

	// PackageImportPath returns the import path of the generated package, so a Go type an
	// override names in the package itself is written without importing it.
	//
	// Returns string which is the import path, or empty when it is not known. Only Generate
	// needs it.
	PackageImportPath() string
}

// CatalogueBuilder builds the schema catalogue for one run. A schema.SchemaSourcePort
// supplies one through its BuildCatalogue method.
type CatalogueBuilder func(ctx context.Context) (*sqlmodel.Catalogue, []diag.SourceError, error)

// Limits bounds the input one generation reads and the diagnostics it reports. A zero
// field selects its default.
type Limits struct {
	// MaxFileBytes caps the size of each migration, declared schema and query file. It
	// defaults to sqlfile.DefaultMaxFileBytes and cannot exceed sqlfile.MaxFileBytesCeiling.
	MaxFileBytes int64

	// MaxFiles caps entries in each migration, declared schema or query directory. It
	// defaults to sqlfile.DefaultMaxFiles.
	MaxFiles int

	// MaxQueries caps the query blocks one generation analyses, counting a block that gives
	// no query, such as one whose header is malformed. The default is DefaultMaxQueries.
	MaxQueries int

	// MaxTotalBytes caps the bytes one generation reads across all migration, declared
	// schema and query files. It defaults to sqlfile.DefaultMaxTotalBytes.
	MaxTotalBytes int64

	// MaxDiagnostics caps the diagnostics one run reports, and the rest are summarised in
	// one Q066 diagnostic at the highest severity among them. The default is
	// DefaultMaxDiagnostics.
	MaxDiagnostics int
}

// Config configures a Pipeline. Dialect and Emitter are required.
type Config struct {
	// Dialect parses and analyses the SQL.
	Dialect dialect.DialectPort

	// Emitter generates the Go source. It is required because the caller picks the emitter,
	// the database/sql one by default.
	Emitter emit.EmitterPort

	// BuildCatalogue, when set, builds the catalogue in place of replaying the migrations.
	BuildCatalogue CatalogueBuilder

	// SchemaDDL, when set, states the schema as DDL, which is replayed in place of the
	// migrations, as they would be. It takes precedence over BuildCatalogue.
	SchemaDDL schema.DDLReaderPort

	// ExternalSchemas supplies the reader factory required by requests with external DDL.
	ExternalSchemas schema.DDLFilesPort

	// RuntimeTables names the tables the migration runtime keeps in a database, which a
	// catalogue from BuildCatalogue leaves out, matched in every schema without regard to
	// case. Nil leaves every table.
	RuntimeTables []string

	// Settings selects the vocabulary for directives, diagnostics and generated code.
	//
	// Nil selects preset.Default().
	Settings *preset.Preset

	// PackageNames supplies Go import aliases for emission.
	PackageNames map[string]string

	// Clock times each generation for the trace log, and nil selects observe.SystemClock().
	Clock observe.Clock

	// Logger receives the pipeline's log records when the context carries no logger. Nil
	// leaves slog.Default() as the fallback.
	Logger *slog.Logger

	// Observer receives the pipeline's stage spans. Nil keeps the observer carried by the
	// context, or none.
	Observer observe.ObserverPort

	// TypeOverrides maps SQL types to Go types, ahead of the preset's type slots and the
	// emitter's and built-in defaults.
	TypeOverrides []gotypes.TypeOverride

	// CustomFunctions declares functions the dialect does not know, such as those of a
	// loadable extension.
	CustomFunctions []sqlmodel.CustomFunctionConfig

	// Limits bounds the input one generation reads.
	Limits Limits

	// SkipFailingQueries makes Generate leave out each query with an error diagnostic of its
	// own, from its analysis or from the emitter's CheckerPort, and generate the rest of the
	// package, as Generation.Partial reports. An error diagnostic that is no one query's own
	// still stops generation.
	SkipFailingQueries bool
}

// Generation is the outcome of Generate.
type Generation struct {
	// Files holds the generated files for every query but those left out, or none when an
	// error diagnostic stopped generation.
	Files []gomodel.GeneratedFile

	// Methods maps the name of each query the files generate to the name of the method that
	// runs it, as the naming plan gave it, which differs from the query's name where it
	// would meet another generated name. It is nil when no files were generated.
	Methods map[string]string

	// Queries holds every analysed query, those left out included.
	Queries []*sqlmodel.AnalysedQuery

	// Diagnostics holds every diagnostic of the run, in source order, each reported once, up
	// to Limits.MaxDiagnostics and then one Q066 diagnostic summarising the rest.
	Diagnostics []diag.SourceError

	// Partial reports a generation that left out at least one query with an error diagnostic
	// of its own and generated the rest, under Config.SkipFailingQueries.
	Partial bool
}

// Pipeline runs generations for one dialect, emitter and preset. It holds no state
// between runs and is safe for concurrent use.
type Pipeline struct {
	// Analyser owns the SQL stages shared by generation and standalone analysis.
	*Analyser

	// typeOverrides selects generation destinations.
	typeOverrides []gotypes.TypeOverride

	// emitter generates the Go source.
	emitter emit.EmitterPort

	// emitterCapabilities holds the optional ports the emitter implements, resolved once
	// when New builds the pipeline.
	emitterCapabilities emit.Capabilities

	// reservation holds the names the emitter's generated code uses, which the naming plan
	// avoids.
	reservation emit.Reservation

	// typeSlots stores the type destinations selected by the preset.
	typeSlots gomodel.TypeSlots

	// style holds the preset options for the emitter.
	style emit.Style

	// namedTypes reports whether the naming plan names enum and struct types and the type
	// mapping resolves them to the named types, which the generated models declare. A preset
	// whose enum or struct slot names a Go type keeps that type instead.
	namedTypes bool

	// skipFailingQueries leaves out each query with an error diagnostic of its own and
	// generates the rest.
	skipFailingQueries bool
}

// Analyser builds catalogue and query facts for one dialect.
type Analyser struct {
	// bound holds the adapter and its metadata shared with each catalogue and query builder.
	bound *dialect.AnalysisDialect

	// buildCatalogue, when set, builds the catalogue in place of the migrations.
	buildCatalogue CatalogueBuilder

	// schemaDDL, when set, states the schema as DDL replayed in place of the migrations.
	schemaDDL schema.DDLReaderPort

	// externalSchemas opens a DDL reader for the request's external schema path.
	externalSchemas schema.DDLFilesPort

	// runtimeTables names the tables a catalogue from buildCatalogue leaves out.
	runtimeTables []string

	// clock times each generation and is never nil.
	clock observe.Clock

	// logger, when set, is used when the context carries no logger.
	logger *slog.Logger

	// observer, when set, replaces the observer carried by the context.
	observer observe.ObserverPort

	// columnNullability holds the configured SQL policies for specific columns.
	columnNullability []sqlmodel.ColumnOverride

	// typeNullability holds policies for every column with the given SQL type.
	typeNullability []sqlanalysis.NullabilityOverride

	// customFunctions declares functions the dialect does not know.
	customFunctions []sqlmodel.CustomFunctionConfig

	// prefixes controls the directive names accepted in SQL.
	prefixes directive.PrefixPolicy

	// info describes the dialect, read and checked once when New builds the pipeline.
	info dialect.Info

	// nonNullElements selects the default nullability of collection elements.
	nonNullElements bool

	// limits bounds the input, with defaults applied.
	limits Limits
}

// New creates a pipeline.
//
// Takes config (Config) which configures the pipeline.
//
// Returns *Pipeline which is ready to run generations.
// Returns error which wraps fault.ErrNoSource when the dialect is missing,
// fault.ErrInvalidConfig when the emitter is missing, when the settings, a limit, a type
// override or a custom function are invalid, or when the query-names file or function, or
// the interface's name, is a name the emitter already uses, or fault.ErrPanic when the
// dialect's Info or the emitter's naming reservation panicked.
func New(config Config) (*Pipeline, error) {
	analysing, err := NewAnalyser(config)
	if err != nil {
		return nil, err
	}
	guarded := logging.WithFallbackLogger(context.Background(), config.Logger)
	emitter := config.Emitter
	if emitter == nil {
		return nil, fmt.Errorf("an emitter is required: %w", fault.ErrInvalidConfig)
	}
	settings := runSettings(config.Settings)
	style := preset.StyleOf(&settings, config.PackageNames)
	facts := analysing.info.Facts.Clone()
	reservation, err := reservationFor(guarded, emitter, &facts, &style)
	if err != nil {
		return nil, err
	}
	if err := validateReservedNames(reservation, &style, &facts); err != nil {
		return nil, err
	}

	return &Pipeline{
		Analyser:            analysing,
		style:               style,
		typeSlots:           settings.Types,
		typeOverrides:       config.TypeOverrides,
		emitter:             emitter,
		emitterCapabilities: emit.CapabilitiesOf(emitter),
		reservation:         reservation,
		namedTypes:          true,
		skipFailingQueries:  config.SkipFailingQueries,
	}, nil
}

// NewAnalyser builds the SQL stages without constructing or invoking an emitter.
//
// Takes config (Config) which configures the dialect, sources and SQL policy.
//
// Returns *Analyser which can analyse SQL.
// Returns error when the dialect or its configuration is invalid.
func NewAnalyser(config Config) (*Analyser, error) {
	if config.Dialect == nil {
		return nil, fmt.Errorf("a dialect is required: %w", fault.ErrNoSource)
	}
	guarded := logging.WithFallbackLogger(context.Background(), config.Logger)
	bound := dialect.ForAnalysis(config.Dialect)
	info, err := ReadDialectInfo(guarded, bound)
	if err != nil {
		return nil, err
	}

	settings := runSettings(config.Settings)
	if err := settings.Validate(); err != nil {
		return nil, err
	}

	limits, err := validateConfig(&config)
	if err != nil {
		return nil, err
	}

	columns, types := elementSettings(config.TypeOverrides)
	return &Analyser{
		bound:             bound,
		info:              info,
		buildCatalogue:    config.BuildCatalogue,
		schemaDDL:         config.SchemaDDL,
		externalSchemas:   config.ExternalSchemas,
		runtimeTables:     slices.Clone(config.RuntimeTables),
		clock:             cmp.Or(config.Clock, observe.SystemClock()),
		logger:            config.Logger,
		observer:          config.Observer,
		columnNullability: columns,
		typeNullability:   types,
		customFunctions:   config.CustomFunctions,
		prefixes:          directive.PrefixPolicy{Prefixes: preset.Prefixes(settings.Directives), RequireCanonical: settings.Directives.RequireCanonical},
		nonNullElements:   settings.NonNullElements,
		limits:            limits,
	}, nil
}

// runSettings returns the configured preset or its defaults.
//
// Takes configured (*preset.Preset) which supplies the preset, or is nil to use the
// defaults.
//
// Returns preset.Preset which holds the selected preset.
func runSettings(configured *preset.Preset) preset.Preset {
	if configured != nil {
		return *configured
	}
	return preset.Default()
}

// Header returns the first line of every file the pipeline generates.
//
// Returns string which is the preset's header.
func (p *Pipeline) Header() string {
	return p.style.Header
}

// Generate builds the catalogue, analyses queries and emits Go source.
//
// SkipFailingQueries omits queries with their own error diagnostics. Errors affecting
// migrations, the catalogue or the package still stop generation.
//
// Takes request (Request) which names the migrations, the queries and the package.
//
// Returns Generation which holds the generated files, which are empty when generation
// stopped, the analysed queries, and every diagnostic of the run, in source order, each
// reported once.
// Returns error when there is a fatal problem, such as invalid input, unreadable files, a
// limit exceeded, cancellation, an emitter failure, or a panic recovered from a host or
// dialect call, which wraps fault.ErrPanic. Error-severity diagnostics are not errors.
func (p *Pipeline) Generate(ctx context.Context, request Request) (Generation, error) {
	return p.generate(ctx, request, nil)
}

// Vet builds the catalogue and analyses every query without emitting code. Where the
// analysis leaves queries to generate, it also asks an emitter that implements
// emit.CheckerPort what it would refuse, as Generate does before emitting, so a query the
// emitter cannot serve is reported by vet as well.
//
// Takes request (Request) which names the migrations and the queries. The package name
// names the package the emitter would check, and a name that is no Go identifier, or the
// blank identifier, skips that check.
//
// Returns []*sqlmodel.AnalysedQuery which holds the analysed queries.
// Returns []diag.SourceError which holds every diagnostic of the run, in source order,
// each reported once.
// Returns error when there is a fatal problem, as Generate does.
func (p *Pipeline) Vet(
	ctx context.Context,
	request Request,
) (queries []*sqlmodel.AnalysedQuery, diagnostics []diag.SourceError, err error) {
	ctx = p.contextFor(ctx)
	ctx, end := observe.From(ctx).Start(ctx, observe.StageVet)
	defer func() { end(err) }()
	err = panicguard.Run(ctx, operationVet, func() error {
		var vetErr error
		queries, diagnostics, vetErr = p.vet(ctx, request)
		return vetErr
	})
	if err != nil {
		return nil, nil, err
	}
	return queries, diagnostics, nil
}

// Catalogue builds the schema from the configured source or the requested migrations.
//
// Takes request (AnalysisRequest) which supplies migrations for schema replay.
//
// Returns *sqlmodel.Catalogue which holds the schema.
// Returns []diag.SourceError which holds the diagnostics found while building it, each
// reported once.
// Returns error when there is a fatal problem.
func (p *Analyser) Catalogue(ctx context.Context, request AnalysisRequest) (*sqlmodel.Catalogue, []diag.SourceError, error) {
	ctx = p.contextFor(ctx)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	var (
		catalogue   *sqlmodel.Catalogue
		diagnostics []diag.SourceError
	)
	err := panicguard.Run(ctx, operationCatalogue, func() error {
		var buildErr error
		catalogue, diagnostics, buildErr = p.buildCatalogueFor(ctx, request, sqlfile.NewByteBudget(p.limits.MaxTotalBytes))
		return buildErr
	})
	if err != nil {
		return nil, nil, err
	}
	return catalogue, collectDiagnostics(p.limits.MaxDiagnostics, p.missingObjectHint(), diagnostics), nil
}

// vet analyses every query and asks the emitter's CheckerPort what it refuses, as Vet
// describes.
//
// Takes request (Request) which names the migrations and the queries.
//
// Returns []*sqlmodel.AnalysedQuery which holds the analysed queries.
// Returns []diag.SourceError which holds every diagnostic of the run.
// Returns error when there is a fatal problem.
func (p *Pipeline) vet(ctx context.Context, request Request) ([]*sqlmodel.AnalysedQuery, []diag.SourceError, error) {
	analysed, err := p.analyse(ctx, request)
	if err != nil {
		return nil, nil, err
	}
	if err := p.bindParameterElements(ctx, &analysed); err != nil {
		return nil, nil, err
	}
	overrides := p.analyseDestinations(&analysed)
	packageName := request.PackageName()
	if !preset.IsDeclarableName(packageName) || (fault.HasErrors(analysed.diagnostics) && (!p.skipFailingQueries || analysed.packageErrors)) {
		return analysed.queries, analysed.diagnostics, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	generated := generatedPackage{name: packageName, path: request.PackageImportPath(), overrides: overrides, details: nil}
	_, checked, _ := p.checkedRequest(ctx, generated, analysed.catalogue, analysed.acceptedQueries())
	analysed.collector.add(checked...)
	return analysed.queries, analysed.collector.collected(), nil
}

// contextFor attaches the pipeline's observer, when set, to a context, and the pipeline's
// logger when the context carries none. The logger is resolved here once, so the code it
// calls reuses it.
//
// Returns context.Context which carries the logger and observer.
func (p *Analyser) contextFor(ctx context.Context) context.Context {
	if p.logger != nil {
		ctx = logging.WithFallbackLogger(ctx, p.logger)
	}
	if p.observer != nil {
		ctx = observe.ContextWithObserver(ctx, p.observer)
	}
	ctx, _ = logging.From(ctx)
	return ctx
}

// analyse builds the catalogue and analyses every query. The migration and query files it
// reads share one byte budget, Limits.MaxTotalBytes, and the diagnostics it reports are
// collected under Limits.MaxDiagnostics.
//
// Takes request (AnalysisRequest) which names the migrations and the queries.
//
// Returns analysis which holds the catalogue, the analysed queries, every diagnostic, and
// which errors are some query's own.
// Returns error when there is a fatal problem.
func (p *Analyser) analyse(ctx context.Context, request AnalysisRequest) (analysis, error) {
	budget := sqlfile.NewByteBudget(p.limits.MaxTotalBytes)
	queryFiles, queryDirectory, err := p.querySource(request, budget)
	if err != nil {
		return analysis{}, err
	}

	catalogue, catalogueDiagnostics, err := p.buildCatalogueFor(ctx, request, budget)
	if err != nil {
		return analysis{}, err
	}

	collector := newDiagnosticCollector(p.limits.MaxDiagnostics, p.missingObjectHint())
	collector.add(catalogueDiagnostics...)
	analysed, err := p.analyseQueries(ctx, catalogue, queryFiles, queryDirectory, collector)
	if err != nil {
		return analysis{}, fmt.Errorf("analysing queries: %w", err)
	}

	analysed.catalogue = catalogue
	analysed.catalogueDiagnostics = catalogueDiagnostics
	analysed.collector = collector
	analysed.packageErrors = analysed.packageErrors || fault.HasErrors(catalogueDiagnostics)
	analysed.diagnostics = collector.collected()
	return analysed, nil
}

// querySource resolves the file system and directory the queries are read from.
//
// Takes request (AnalysisRequest) which names the queries.
// Takes budget (*sqlfile.ByteBudget) which caps the bytes the run reads in total.
//
// Returns sqlfile.FileReader which reads the query files.
// Returns string which is the cleaned query directory.
// Returns error which wraps fault.ErrNoSource when there is no query file system, or
// fault.ErrInvalidConfig when the directory is not a valid path.
func (p *Analyser) querySource(request AnalysisRequest, budget *sqlfile.ByteBudget) (sqlfile.FileReader, string, error) {
	queries, queryDirectory := request.QuerySource()
	if queries == nil {
		queries, _ = request.MigrationSource()
	}
	if queries == nil {
		return nil, "", fmt.Errorf("no query files to read: %w", fault.ErrNoSource)
	}
	directory, err := cleanDirectory("query", queryDirectory)
	if err != nil {
		return nil, "", err
	}
	return p.openFiles(budget)(queries), directory, nil
}

// buildCatalogueFor builds the catalogue for query analysis.
//
// External DDL is read first. A declared schema takes precedence over a catalogue source.
// If neither is configured, the run replays migrations. Replay starts with the custom
// functions and column type overrides available to view and function definitions.
//
// Takes request (AnalysisRequest) which names the migrations and external schema files.
// Takes budget (*sqlfile.ByteBudget) which caps the bytes the run reads in total.
//
// Returns *sqlmodel.Catalogue which holds the schema.
// Returns []diag.SourceError which holds any diagnostics.
// Returns error when the catalogue cannot be built.
func (p *Analyser) buildCatalogueFor(
	ctx context.Context,
	request AnalysisRequest,
	budget *sqlfile.ByteBudget,
) (catalogue *sqlmodel.Catalogue, diagnostics []diag.SourceError, err error) {
	ctx, end := observe.From(ctx).Start(ctx, observe.StageCatalogue)
	defer func() { end(err) }()

	externalScripts, err := p.readExternalSchemas(ctx, request, budget)
	if err != nil {
		return nil, nil, err
	}

	switch {
	case p.schemaDDL != nil:
		catalogue, diagnostics, err = p.replaySchemaDDL(ctx, externalScripts, budget)
	case p.buildCatalogue != nil:
		catalogue, diagnostics, err = p.adoptSchemaSource(ctx, externalScripts)
	default:
		catalogue, diagnostics, err = p.replayMigrations(ctx, request, externalScripts, budget)
	}
	return catalogue, namedDiagnostics(diagnostics, p.catalogueOrigin()), err
}

// catalogueOrigin identifies the input that supplied the catalogue's files.
//
// Returns diag.SourceOrigin which is OriginSchema for schema DDL or a schema source and
// OriginMigration otherwise.
func (p *Analyser) catalogueOrigin() diag.SourceOrigin {
	if p.schemaDDL != nil || p.buildCatalogue != nil {
		return diag.OriginSchema
	}
	return diag.OriginMigration
}

// missingObjectHint is the help an unknown column or relation warning carries. It names
// the schema source the run reads, a schema source when one is set and the migrations
// otherwise.
//
// Returns string which is the help.
func (p *Analyser) missingObjectHint() string {
	if p.schemaDDL != nil {
		return "check the spelling, and check that " + p.schemaDDL.SchemaDescription() + " holds it"
	}
	if p.buildCatalogue != nil {
		return "check the spelling, and check that the schema source holds it"
	}
	return "check the spelling, and check that a migration creates it"
}

// adoptSchemaSource copies a source catalogue and prepares the copy for query analysis.
//
// The copy omits nil entries and includes configured functions. Runtime tables are
// removed after external DDL is applied so external DDL cannot restore them. Type
// overrides are applied before resolving view definitions.
//
// Takes externalScripts ([]schema.DDLScript) which hold optional analysis-only DDL.
//
// Returns *sqlmodel.Catalogue which holds the schema.
// Returns []diag.SourceError which holds diagnostics from the source, external DDL, type
// overrides and view definitions.
// Returns error when the source fails, panics or returns no catalogue, or the context is
// cancelled.
func (p *Analyser) adoptSchemaSource(ctx context.Context, externalScripts []schema.DDLScript) (*sqlmodel.Catalogue, []diag.SourceError, error) {
	catalogue, diagnostics, err := p.callSchemaSource(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf(buildingCatalogueFormat, err)
	}
	if catalogue == nil {
		return nil, nil, fmt.Errorf("the schema source returned no catalogue: %w", fault.ErrNoSource)
	}
	catalogue = cataloguebuilder.Clone(catalogue)
	dropNilEntries(catalogue)
	cataloguebuilder.Adopt(catalogue, &p.info)
	cataloguebuilder.MergeCustomFunctions(catalogue, p.bound.Dialect, p.customFunctions)
	diagnostics = slices.Clone(diagnostics)
	if len(externalScripts) > 0 {
		externalDiagnostics, externalErr := cataloguebuilder.ApplyExternalDDLToCatalogue(ctx, p.bound, catalogue, externalScripts, p.prefixes.Prefixes, p.columnNullability)
		if externalErr != nil {
			return nil, nil, fmt.Errorf(buildingCatalogueFormat, externalErr)
		}
		diagnostics = append(diagnostics, externalDiagnostics...)
		cataloguebuilder.Adopt(catalogue, &p.info)
	}
	cataloguebuilder.LeaveOutTables(catalogue, p.runtimeTables)
	diagnostics = append(diagnostics, cataloguebuilder.ApplyColumnTypeOverrides(catalogue, p.columnNullability)...)
	diagnostics = append(diagnostics, p.unmatchedElementTypes(catalogue)...)
	viewDiagnostics, err := cataloguebuilder.TypeViewsFromDefinitions(ctx, p.bound, catalogue)
	if err != nil {
		return nil, nil, fmt.Errorf("typing views: %w", err)
	}
	return catalogue, append(diagnostics, viewDiagnostics...), nil
}

// openFiles provides the same file and directory limits for all SQL inputs in a run.
//
// Takes budget (*sqlfile.ByteBudget) which caps the run's total bytes.
//
// Returns schema.OpenFiles which wraps each filesystem in a reader with the shared byte
// budget.
func (p *Analyser) openFiles(budget *sqlfile.ByteBudget) schema.OpenFiles {
	return func(filesystem fs.FS) sqlfile.FileReader {
		return sqlfile.NewFSReader(filesystem, p.limits.MaxFileBytes, p.limits.MaxFiles).WithBudget(budget)
	}
}

// replaySchemaDDL builds the catalogue by replaying declared DDL after external DDL.
//
// Both sources can use configured functions and column overrides. The result omits
// runtime tables.
//
// Takes externalScripts ([]schema.DDLScript) which hold optional analysis-only DDL.
// Takes budget (*sqlfile.ByteBudget) which caps the run's total bytes.
//
// Returns *sqlmodel.Catalogue which holds the schema.
// Returns []diag.SourceError which holds replay and type override diagnostics.
// Returns error when the source fails or panics, or the context is cancelled.
func (p *Analyser) replaySchemaDDL(
	ctx context.Context,
	externalScripts []schema.DDLScript,
	budget *sqlfile.ByteBudget,
) (*sqlmodel.Catalogue, []diag.SourceError, error) {
	scripts, err := panicguard.RunValue(ctx, operationSchemaDDL, func() ([]schema.DDLScript, error) {
		return p.schemaDDL.ReadDDL(ctx, p.openFiles(budget))
	})
	if err != nil {
		return nil, nil, fmt.Errorf("reading the schema source's DDL: %w", err)
	}
	catalogue, diagnostics, err := cataloguebuilder.ReplayDDL(ctx, p.bound, scripts, p.prefixes.Prefixes,
		cataloguebuilder.Seed{CustomFunctions: p.customFunctions, ColumnOverrides: p.columnNullability, ExternalDDL: externalScripts})
	if err != nil {
		return nil, nil, fmt.Errorf(buildingCatalogueFormat, err)
	}
	cataloguebuilder.Adopt(catalogue, &p.info)
	cataloguebuilder.LeaveOutTables(catalogue, p.runtimeTables)
	diagnostics = append(diagnostics, cataloguebuilder.ApplyColumnTypeOverrides(catalogue, p.columnNullability)...)
	diagnostics = append(diagnostics, p.unmatchedElementTypes(catalogue)...)
	return catalogue, diagnostics, nil
}

// replayMigrations builds the catalogue by applying migrations after external DDL.
//
// Both sources can use configured functions and column overrides.
//
// Takes request (AnalysisRequest) which names the migrations.
// Takes externalScripts ([]schema.DDLScript) which hold optional analysis-only DDL.
// Takes budget (*sqlfile.ByteBudget) which caps the bytes the run reads in total.
//
// Returns *sqlmodel.Catalogue which holds the schema.
// Returns []diag.SourceError which holds the replay's diagnostics.
// Returns error which wraps fault.ErrNoSource when there is no migration filesystem, or
// the cause when migration replay fails.
func (p *Analyser) replayMigrations(
	ctx context.Context,
	request AnalysisRequest,
	externalScripts []schema.DDLScript,
	budget *sqlfile.ByteBudget,
) (*sqlmodel.Catalogue, []diag.SourceError, error) {
	migrations, migrationDirectory := request.MigrationSource()
	if migrations == nil {
		return nil, nil, fmt.Errorf("no migrations or schema source to build the catalogue from: %w", fault.ErrNoSource)
	}
	directory, err := cleanDirectory("migration", migrationDirectory)
	if err != nil {
		return nil, nil, err
	}
	reader := p.openFiles(budget)(migrations)
	provider := cataloguebuilder.NewMigrationCatalogueProvider(p.bound, reader, directory, p.prefixes.Prefixes,
		cataloguebuilder.Seed{CustomFunctions: p.customFunctions, ColumnOverrides: p.columnNullability, ExternalDDL: externalScripts})
	catalogue, diagnostics, err := provider.BuildCatalogue(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf(buildingCatalogueFormat, err)
	}
	cataloguebuilder.Adopt(catalogue, &p.info)
	diagnostics = append(diagnostics, cataloguebuilder.ApplyColumnTypeOverrides(catalogue, p.columnNullability)...)
	diagnostics = append(diagnostics, p.unmatchedElementTypes(catalogue)...)
	return catalogue, diagnostics, nil
}

// analyseQueries reads query files in source order and gathers independent block results
// in that same order.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the schema.
// Takes reader (sqlfile.FileReader) which reads the query files.
// Takes directory (string) which is the query directory.
// Takes collector (*diagnosticCollector) which receives the queries' diagnostics.
//
// Returns analysis which holds the analysed queries, the queries and blocks with error
// diagnostics of their own, and whether two queries share a name.
// Returns error when the files cannot be read, the query limit is exceeded, the emitter
// panics, or the context is cancelled.
func (p *Analyser) analyseQueries(
	ctx context.Context,
	catalogue *sqlmodel.Catalogue,
	reader sqlfile.FileReader,
	directory string,
	collector *diagnosticCollector,
) (analysed analysis, err error) {
	ctx, end := observe.From(ctx).Start(ctx, observe.StageAnalyse)
	defer func() { end(err) }()

	listed, err := sqlfile.ListQueryFiles(ctx, reader, directory)
	if err != nil {
		return analysis{}, err
	}
	for _, subdirectory := range listed.IgnoredSubdirectories {
		collector.add(diagbuild.Block(subdirectory, 1, diag.CodeIgnoredQueryFile, diag.SeverityWarning,
			fmt.Sprintf("the query directory's subdirectory %s holds .sql files, which are not read; generation reads "+
				"only the files directly in the query directory", subdirectory)))
	}
	filenames := listed.Names

	analyser := analyse.NewQueryAnalyser(p.bound, catalogue, p.prefixes)
	elements := p.elementNullability(catalogue)
	analyser.SetElementNullability(elements)

	analysed.collector = collector
	workers := parallel.Workers(!observe.Attached(ctx) && p.bound.ConcurrentQueries != nil && p.bound.ConcurrentQueries.ConcurrentQueryAnalysis())
	batch := queryBatch{analyser: analyser, reader: reader, directory: directory, syntax: p.querySyntax(), workers: workers, maxQueries: p.limits.MaxQueries}
	for len(filenames) > 0 {
		count := min(workers, len(filenames))
		if err := batch.run(ctx, filenames[:count], &analysed); err != nil {
			return analysis{}, err
		}
		filenames = filenames[count:]
	}

	duplicates := check.ValidateDuplicateNames(analysed.queries)
	analysed.packageErrors = fault.HasErrors(duplicates)
	collector.add(duplicates...)
	return analysed, nil
}

// querySyntax describes how the query files are written, with the dialect's lexical rules
// and directive comment prefix, and the run's directive prefixes and roles.
//
// Returns sqlfile.QuerySyntax which SplitQueryFile reads a query file with.
func (p *Analyser) querySyntax() sqlfile.QuerySyntax {
	return sqlfile.QuerySyntax{
		Prefixes:   p.prefixes.Prefixes,
		Directives: directive.Roles(),
		Lexicon:    syntax.Lexicon{LinePrefix: p.info.Comments.LinePrefix, Rules: p.info.Lexical},
	}
}

// emitAccepted emits the accepted queries.
//
// With Config.SkipFailingQueries, queries rejected by the emitter's CheckerPort are
// removed and emission is retried. Retrying stops when every remaining query is accepted
// or the rejection identifies no remaining query to remove, including a rejection of the
// whole request. Each retry removes at least one query.
//
// Takes generated (generatedPackage) which names the generated package.
// Takes catalogue (*sqlmodel.Catalogue) which holds the schema.
// Takes queries ([]*sqlmodel.AnalysedQuery) which are the queries to emit.
// Takes collector (*diagnosticCollector) which receives every emission diagnostic.
// Takes firstCheck (func()) which is called once the first checker diagnostics are
// collected, before emission retries.
//
// Returns emission which holds the files, how many queries the CheckerPort left out, and
// whether an error stopped emission.
// Returns error when the context is cancelled, the emitter fails or panics, or it
// generates two files of one name.
func (p *Pipeline) emitAccepted(
	ctx context.Context,
	generated generatedPackage,
	catalogue *sqlmodel.Catalogue,
	queries []*sqlmodel.AnalysedQuery,
	collector *diagnosticCollector,
	firstCheck func(),
) (emission, error) {
	var outcome emission
	for {
		emitted, err := p.emit(ctx, generated, catalogue, queries, collector, firstCheck)
		firstCheck = nil
		if err != nil {
			return emission{}, err
		}
		if !fault.HasErrors(emitted.diagnostics) {
			outcome.files, outcome.methods = emitted.files, emitted.methods
			return outcome, nil
		}
		remaining := withoutQueries(queries, emitted.refused)
		if !p.skipFailingQueries || len(remaining) == len(queries) {
			outcome.stopped = true
			return outcome, nil
		}
		outcome.leftOut += len(queries) - len(remaining)
		queries = remaining
	}
}

// generate runs emission, optionally retaining the detailed snapshots, turning a panic
// that escapes a host or dialect call into an error.
//
// Takes request (Request) which holds the input sources and generation settings.
// Takes details (*DetailedGeneration) which receives optional snapshots, or is nil for
// ordinary generation.
//
// Returns generation (Generation) which holds the generated files and diagnostics.
// Returns err (error) when the pipeline cannot complete.
func (p *Pipeline) generate(ctx context.Context, request Request, details *DetailedGeneration) (generation Generation, err error) {
	packageName := request.PackageName()
	ctx = p.contextFor(ctx)
	ctx, end := observe.From(ctx).Start(ctx, observe.StageGenerate, slog.String(logFieldPackage, packageName))
	defer func() { end(err) }()
	return panicguard.RunValue(ctx, operationGenerate, func() (Generation, error) {
		return p.runGeneration(ctx, request, details)
	})
}

// runGeneration analyses the queries and emits the accepted ones, as generate describes.
//
// Takes request (Request) which holds the input sources and generation settings.
// Takes details (*DetailedGeneration) which receives optional snapshots, or is nil.
//
// Returns Generation which holds the generated files and diagnostics.
// Returns error when the pipeline cannot complete.
func (p *Pipeline) runGeneration(ctx context.Context, request Request, details *DetailedGeneration) (Generation, error) {
	packageName := request.PackageName()
	ctx, logger := logging.From(ctx)
	started := p.clock.Now()

	if !preset.IsDeclarableName(packageName) {
		return Generation{}, fmt.Errorf("package name %q is not a Go identifier other than the blank identifier: %w", packageName, fault.ErrInvalidConfig)
	}

	analysed, err := p.analyse(ctx, request)
	if err != nil {
		return Generation{}, err
	}
	if details != nil {
		details.Analysis = analysed.product()
		details.Catalogue = cataloguebuilder.Clone(analysed.catalogue)
		details.CatalogueDiagnostics = collectDiagnostics(p.limits.MaxDiagnostics, p.missingObjectHint(), analysed.catalogueDiagnostics)
	}
	overrides := p.analyseDestinations(&analysed)
	if err := p.bindParameterElements(ctx, &analysed); err != nil {
		return Generation{}, err
	}
	generation := Generation{Files: nil, Queries: analysed.queries, Diagnostics: analysed.diagnostics, Methods: nil, Partial: false}

	if fault.HasErrors(analysed.diagnostics) && (!p.skipFailingQueries || analysed.packageErrors) {
		if details != nil {
			details.capture(analysed)
		}
		logStopped(ctx, packageName, len(generation.Diagnostics))
		return generation, nil
	}

	var firstCheck func()
	if details != nil {
		firstCheck = func() { details.capture(analysed) }
	}
	generated := generatedPackage{name: packageName, path: request.PackageImportPath(), overrides: overrides, details: details}
	emitted, err := p.emitAccepted(ctx, generated, analysed.catalogue, analysed.acceptedQueries(), analysed.collector, firstCheck)
	if err != nil {
		return Generation{}, err
	}
	generation.Diagnostics = analysed.collector.collected()
	if emitted.stopped {
		logStopped(ctx, packageName, len(generation.Diagnostics))
		return generation, nil
	}
	generation.Files = emitted.files
	generation.Methods = emitted.methods
	generation.Partial = len(analysed.refused) > 0 || analysed.failedBlocks > 0 || emitted.leftOut > 0

	logger.Log(ctx, logging.LevelTrace, "generation complete",
		slog.String(logFieldPackage, packageName),
		slog.Int("files", len(generation.Files)),
		slog.Int("queries", len(generation.Queries)),
		slog.Bool("partial", generation.Partial),
		slog.Duration("elapsed", p.clock.Now().Sub(started)),
	)
	return generation, nil
}

// checkedPackage ties a naming plan to the driver preparation that checked its queries.
type checkedPackage struct {
	// request holds the queries and naming plan inspected by the driver.
	request *emit.Request

	// prepared holds its diagnostics and package writer.
	prepared emit.PreparedPackage
}

// checkedRequest builds the request an emitter would emit by building the type mapping
// table, planning the package's names, and asking an emitter that implements
// emit.CheckerPort what it refuses. The request holds copies of the queries, which
// emission may finish, so a retry starts from the analysed queries as they were.
//
// Takes generated (generatedPackage) which names the generated package.
// Takes catalogue (*sqlmodel.Catalogue) which holds the schema.
// Takes queries ([]*sqlmodel.AnalysedQuery) which supplies the original queries to copy.
//
// Returns checkedPackage which holds the request and the driver preparation.
// Returns []diag.SourceError which lists naming or emitter diagnostics. A naming failure
// skips the emitter check. A panic in DefaultTypes or Check produces one Q070 error.
// Returns []*sqlmodel.AnalysedQuery which holds the queries the plan or the CheckerPort
// refused with an error, when every error is one query's own, and is nil otherwise.
func (p *Pipeline) checkedRequest(
	ctx context.Context,
	generated generatedPackage,
	catalogue *sqlmodel.Catalogue,
	queries []*sqlmodel.AnalysedQuery,
) (checkedPackage, []diag.SourceError, []*sqlmodel.AnalysedQuery) {
	_, end := observe.From(ctx).Start(ctx, observe.StagePlan)
	defer end(nil)
	facts := p.info.Facts.Clone()
	emitterSlots, slotsErr := p.emitterSlots(ctx, &facts)
	mappings := gotypes.NewTypeMapper(p.bound.Dialect.BuiltinTypes()).WithSchema(catalogue).BuildMappingTable(p.typeOverrides, emitterSlots, p.typeSlots)
	mappings.NullValues = !p.style.NullablePointers && p.emitterCapabilities.DeclaresNullType()

	request := &emit.Request{
		ColumnFieldTags:   nil,
		OutputFieldTags:   nil,
		Catalogue:         modelCatalogue(catalogue, p.elementNullability(catalogue)),
		Types:             mappings,
		Package:           generated.name,
		Dialect:           facts,
		Queries:           cataloguebuilder.CloneQueries(queries),
		DirectivePrefixes: p.prefixes.Prefixes.Accepted(),
		Style:             p.style,
		Naming:            emit.Naming{},
	}
	if generated.overrides != nil {
		bindFieldTags(request, &generated.overrides.Fields, queries)
		for index, query := range queries {
			for field, declaration := range generated.overrides.Queries[query] {
				request.Queries[index].OutputColumns[field].Declaration = new(declaration)
			}
		}
	}
	finishGoTypes(request, mappings, generated.path, generated.overrides)
	checked := checkedPackage{request: request, prepared: emit.PreparedPackage{}}
	if slotsErr != nil {
		return checked, []diag.SourceError{hostFailure(slotsErr)}, nil
	}
	planProblems := p.planNaming(request, mappings)
	diagnostics := problemDiagnostics(planProblems)
	if fault.HasErrors(diagnostics) {
		return checked, diagnostics, analysedQueries(refusedQueries(planProblems), request.Queries, queries)
	}
	prepared, err := p.preparePackage(ctx, request)
	if err != nil {
		return checked, append(diagnostics, hostFailure(err)), nil
	}
	checked.prepared = prepared
	return checked, append(diagnostics, problemDiagnostics(prepared.Problems)...), analysedQueries(refusedQueries(prepared.Problems), request.Queries, queries)
}

// emit builds the type mapping table, plans the package's names, asks an emitter that
// implements emit.CheckerPort what it refuses, and asks the emitter for the Go source.
//
// Takes generated (generatedPackage) which names the generated package.
// Takes catalogue (*sqlmodel.Catalogue) which holds the schema.
// Takes queries ([]*sqlmodel.AnalysedQuery) which are the analysed queries.
// Takes collector (*diagnosticCollector) which receives the attempt's diagnostics.
// Takes firstCheck (func()) which, when set, is called once the attempt's diagnostics are
// collected and before the emitter is asked for the Go source.
//
// Returns attempt which holds the generated files, or none when a name cannot be planned
// or the emitter refuses the request. It also holds a diagnostic for every name that
// cannot be planned and for every problem the emitter's CheckerPort finds, at its query's
// file and line, the emitter not being asked to emit when any is an error. It holds the
// queries the plan or the CheckerPort refused with an error, when every error is one
// query's own, and the method the plan names for each query.
// Returns error when the context is cancelled, the emitter fails or panics, which the
// error wraps with the package's name, or it generates two files of one name.
func (p *Pipeline) emit(
	ctx context.Context,
	generated generatedPackage,
	catalogue *sqlmodel.Catalogue,
	queries []*sqlmodel.AnalysedQuery,
	collector *diagnosticCollector,
	firstCheck func(),
) (attempt, error) {
	if err := ctx.Err(); err != nil {
		return attempt{}, err
	}

	checked, diagnostics, refused := p.checkedRequest(ctx, generated, catalogue, queries)
	collector.add(diagnostics...)
	if firstCheck != nil {
		firstCheck()
	}
	if fault.HasErrors(diagnostics) {
		return attempt{files: nil, diagnostics: diagnostics, refused: refused, methods: nil}, nil
	}
	methods := plannedMethods(checked.request)
	if generated.details != nil {
		generated.details.captureNames(checked.request)
	}
	emitContext, end := observe.From(ctx).Start(ctx, observe.StageEmit)
	files, err := callEmit(emitContext, checked.prepared)
	end(err)
	if err != nil {
		return attempt{}, fmt.Errorf("emitting package %s: %w", generated.name, err)
	}
	if err := checkGeneratedFileNames(files); err != nil {
		return attempt{}, err
	}
	return attempt{files: files, diagnostics: diagnostics, refused: nil, methods: methods}, nil
}

// validateConfig checks a configuration's limits, type overrides and custom functions.
//
// Takes config (*Config) which is the configuration.
//
// Returns Limits which holds the limits with defaults filled in.
// Returns error which wraps fault.ErrInvalidConfig when one of them is invalid.
func validateConfig(config *Config) (Limits, error) {
	limits, err := resolveLimits(config.Limits)
	if err != nil {
		return Limits{}, err
	}
	if err := validateTypeOverrides(config.TypeOverrides); err != nil {
		return Limits{}, err
	}
	if err := cataloguebuilder.ValidateCustomFunctions(config.CustomFunctions); err != nil {
		return Limits{}, err
	}
	return limits, nil
}

// resolveLimits applies the defaults to the zero fields of a Limits and rejects negative
// ones.
//
// Takes configured (Limits) which are the configured limits.
//
// Returns Limits which has every field set.
// Returns error which wraps fault.ErrInvalidConfig when a limit is negative, or the file
// size limit is above sqlfile.MaxFileBytesCeiling.
func resolveLimits(configured Limits) (Limits, error) {
	if configured.MaxFileBytes < 0 || configured.MaxFiles < 0 || configured.MaxQueries < 0 || configured.MaxTotalBytes < 0 ||
		configured.MaxDiagnostics < 0 {
		return Limits{}, fmt.Errorf("limits must not be negative: %w", fault.ErrInvalidConfig)
	}
	if configured.MaxFileBytes > sqlfile.MaxFileBytesCeiling {
		return Limits{}, fmt.Errorf("the file size limit %d is above the ceiling of %d bytes: %w",
			configured.MaxFileBytes, sqlfile.MaxFileBytesCeiling, fault.ErrInvalidConfig)
	}
	if configured.MaxFileBytes == 0 {
		configured.MaxFileBytes = sqlfile.DefaultMaxFileBytes
	}
	if configured.MaxFiles == 0 {
		configured.MaxFiles = sqlfile.DefaultMaxFiles
	}
	if configured.MaxQueries == 0 {
		configured.MaxQueries = DefaultMaxQueries
	}
	if configured.MaxTotalBytes == 0 {
		configured.MaxTotalBytes = sqlfile.DefaultMaxTotalBytes
	}
	if configured.MaxDiagnostics == 0 {
		configured.MaxDiagnostics = DefaultMaxDiagnostics
	}
	return configured, nil
}

// validateTypeOverrides checks that each override names one SQL type or column and
// supplies a supported setting.
//
// Struct tags require a column target.
//
// Takes overrides ([]gotypes.TypeOverride) which are the configured overrides.
//
// Returns error which wraps fault.ErrInvalidConfig for the first unusable override.
func validateTypeOverrides(overrides []gotypes.TypeOverride) error {
	for index := range overrides {
		if problems := TypeOverrideProblems(&overrides[index]); len(problems) > 0 {
			return fmt.Errorf("type override %d: %w", index, problems[0])
		}
	}
	return nil
}

// cleanDirectory normalises a slash-separated directory within a file system, with empty
// meaning the root.
//
// Takes role (string) which names the directory in error messages.
// Takes directory (string) which is the configured directory.
//
// Returns string which is the cleaned directory.
// Returns error which wraps fault.ErrInvalidConfig when the directory is not a valid
// io/fs path.
func cleanDirectory(role, directory string) (string, error) {
	if directory == "" {
		return ".", nil
	}
	cleaned := path.Clean(directory)
	if !fs.ValidPath(cleaned) {
		return "", fmt.Errorf("%s directory %q is not a valid relative, slash-separated path: %w",
			role, directory, fault.ErrInvalidConfig)
	}
	return cleaned, nil
}

// cleanSchemaPath normalises a schema path within its filesystem.
//
// Takes role (string) which names the path in error messages.
// Takes target (string) which is the configured path.
//
// Returns string which is the cleaned path. An empty input becomes ".".
// Returns error which wraps fault.ErrInvalidConfig when the path is not a valid io/fs
// path.
func cleanSchemaPath(role, target string) (string, error) {
	if target == "" {
		return ".", nil
	}
	cleaned := path.Clean(target)
	if !fs.ValidPath(cleaned) {
		return "", fmt.Errorf("%s path %q is not a valid relative, slash-separated path: %w",
			role, target, fault.ErrInvalidConfig)
	}
	return cleaned, nil
}

// logStopped records, for diagnosing Seagull itself, that error diagnostics stopped a
// generation. The caller reports the diagnostics, so nothing is logged above
// logging.LevelInternal.
//
// Takes packageName (string) which names the generated package.
// Takes diagnostics (int) which is how many diagnostics the run reported.
func logStopped(ctx context.Context, packageName string, diagnostics int) {
	_, logger := logging.From(ctx)
	logger.Log(ctx, logging.LevelInternal, "generation stopped by error diagnostics",
		slog.String(logFieldPackage, packageName),
		slog.Int("diagnostics", diagnostics),
	)
}
