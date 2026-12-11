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

package app

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"seagull.sh/seagull/internal/bookkeeping"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/databasesql"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/observe"
	"seagull.sh/seagull/internal/pipeline"
	"seagull.sh/seagull/internal/preset"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlanalysis"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/sqlmodel"
)

// defaultRuntimeTables holds the bookkeeping tables filtered from a source unless
// WithRuntimeTables replaces them.
var defaultRuntimeTables = func() []string {
	var tables []string
	for _, name := range bookkeeping.ForNamespace(bookkeeping.DefaultNamespace).RuntimeTables() {
		tables = append(tables, name)
	}
	return tables
}()

// Option configures a Generator.
type Option interface {
	// apply updates the generator settings.
	//
	// Takes settings (*settings) which receives the option.
	apply(settings *settings)
}

// AnalysisOption configures SQL analysis. It may also configure generation.
type AnalysisOption func(*settings)

// apply applies an SQL analysis option to the settings shared by both entry points.
//
// Takes settings (*settings) which receives the option.
func (option AnalysisOption) apply(settings *settings) {
	if option == nil {
		settings.reject("nil analysis option")
		return
	}
	option(settings)
}

// generationOption configures the generation path.
type generationOption func(*settings)

// apply applies a generation option.
//
// Takes settings (*settings) which receives the option.
func (option generationOption) apply(settings *settings) { option(settings) }

// settings collects the options passed to New.
type settings struct {
	// emitter generates the Go source, and nil selects the database/sql emitter.
	emitter emit.EmitterPort

	// schemaSource, when set, builds the catalogue in place of the migrations.
	schemaSource schema.SchemaSourcePort

	// externalSchemas opens DDL readers for requests that name external schema files.
	externalSchemas schema.DDLFilesPort

	// clock times each run.
	clock observe.Clock

	// logger receives the generator's log records when a run's context carries none.
	logger *slog.Logger

	// observer receives the generator's stage spans.
	observer observe.ObserverPort

	// directives, when set, replaces the preset's canonical prefix and aliases.
	directives *Directives

	// foreign, when set, replaces the preset's foreign prefixes.
	foreign []string

	// typeOverrides maps SQL types to Go types.
	typeOverrides []TypeOverride

	// packageNames maps import paths to the names their packages declare.
	packageNames map[string]string

	// customFunctions declares functions the dialect does not know.
	customFunctions []CustomFunction

	// runtimeTables names the tables a schema source's catalogue leaves out.
	runtimeTables []string

	// problems collects options that cannot be applied.
	problems []error

	// preset is the vocabulary of directives, diagnostics and generated code.
	preset Preset

	// limits bounds the input of each run.
	limits pipeline.Limits

	// foreignSet records that WithForeignDirectivePrefixes was called.
	foreignSet bool

	// skipFailingQueries leaves out each query with an error diagnostic of its own and
	// generates the rest.
	skipFailingQueries bool
}

// newSettings returns the settings New starts from, the default preset with no options.
//
// Returns *settings which holds the defaults.
func newSettings() *settings {
	return &settings{
		emitter:            nil,
		schemaSource:       nil,
		externalSchemas:    nil,
		clock:              nil,
		logger:             nil,
		observer:           nil,
		directives:         nil,
		foreign:            nil,
		typeOverrides:      nil,
		packageNames:       nil,
		customFunctions:    nil,
		runtimeTables:      defaultRuntimeTables,
		problems:           nil,
		preset:             DefaultPreset(),
		limits:             pipeline.Limits{MaxFileBytes: 0, MaxFiles: 0, MaxQueries: 0, MaxTotalBytes: 0, MaxDiagnostics: 0},
		foreignSet:         false,
		skipFailingQueries: false,
	}
}

// pipelineConfig validates the collected options and converts them to the pipeline's
// configuration. The type overrides and custom functions are copied deeply, so the
// generator owns its copies and a caller's later change reaches neither its validation
// nor a run.
//
// Takes engine (dialect.DialectPort) which is the dialect passed to New.
//
// Returns pipeline.Config which configures the pipeline.
// Returns error which wraps ErrNoSource or ErrInvalidConfig when an option cannot be
// applied.
func (s *settings) pipelineConfig(engine dialect.DialectPort) (pipeline.Config, error) {
	problems := s.problems
	if err := requireDialect(engine); err != nil {
		problems = append([]error{err}, problems...)
	}
	if err := errors.Join(problems...); err != nil {
		return pipeline.Config{}, err
	}

	chosen := s.preset
	if s.directives != nil {
		chosen.Directives.Canonical = s.directives.Canonical
		chosen.Directives.Aliases = s.directives.Aliases
	}
	if s.foreignSet {
		chosen.Directives.Foreign = s.foreign
	}

	buildCatalogue, schemaDDL := s.sourceReaders()

	return pipeline.Config{
		Dialect:            engine,
		Emitter:            s.emitter,
		BuildCatalogue:     buildCatalogue,
		SchemaDDL:          schemaDDL,
		ExternalSchemas:    s.externalSchemas,
		RuntimeTables:      slices.Clone(s.runtimeTables),
		Settings:           &chosen,
		PackageNames:       maps.Clone(s.packageNames),
		Clock:              cmp.Or(s.clock, observe.SystemClock()),
		Logger:             s.logger,
		Observer:           s.observer,
		TypeOverrides:      cloneTypeOverrides(s.typeOverrides),
		CustomFunctions:    cloneCustomFunctions(s.customFunctions),
		Limits:             s.limits,
		SkipFailingQueries: s.skipFailingQueries,
	}, nil
}

// sourceReaders selects the replay or catalogue operation supplied by the source.
//
// Returns pipeline.CatalogueBuilder which builds the catalogue directly, or nil when the
// source supplies DDL or no source is set.
// Returns schema.DDLReaderPort which reads the source's DDL for replay, or nil when the
// source does not supply DDL.
func (s *settings) sourceReaders() (pipeline.CatalogueBuilder, schema.DDLReaderPort) {
	var buildCatalogue pipeline.CatalogueBuilder
	var schemaDDL schema.DDLReaderPort
	if ddl, states := s.schemaSource.(schema.DDLSourcePort); states {
		schemaDDL = ddl
	} else if s.schemaSource != nil {
		buildCatalogue = s.schemaSource.BuildCatalogue
	}
	return buildCatalogue, schemaDDL
}

// WithSchemaSource derives a generator for an external source using the validated
// dialect, analysis policy, emitter and reserved names of this generator.
//
// Takes source (schema.SchemaSourcePort) which provides the catalogue or its DDL.
// Takes runtimeTables (...string) which replace the original runtime-table exclusions.
//
// Returns *Generator which reads source for every run.
// Returns error when the generator was not built by New, or source or a table name is
// rejected.
func (g *Generator) WithSchemaSource(source schema.SchemaSourcePort, runtimeTables ...string) (*Generator, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	var selected settings
	WithSchemaSource(source)(&selected)
	WithRuntimeTables(runtimeTables...)(&selected)
	if err := errors.Join(selected.problems...); err != nil {
		return nil, err
	}
	buildCatalogue, ddl := selected.sourceReaders()
	built := g.pipeline.WithSchemaSource(buildCatalogue, ddl, selected.runtimeTables)
	return &Generator{pipeline: built, analyser: &Analyser{pipeline: built.Analyser}}, nil
}

// chosenEmitter returns the emitter a generator runs, either the one WithEmitter set or
// the database/sql emitter, whose placeholders come from the dialect's metadata.
//
// Returns emit.EmitterPort which generates the Go source.
func (s *settings) chosenEmitter() emit.EmitterPort {
	if s.emitter != nil {
		return s.emitter
	}
	return databasesql.New()
}

// reject records an option that cannot be applied, so New returns it.
//
// Takes format (string) which describes the problem.
// Takes arguments (...any) which fill the description.
func (s *settings) reject(format string, arguments ...any) {
	s.problems = append(s.problems, fmt.Errorf("%s: %w", fmt.Sprintf(format, arguments...), fault.ErrInvalidConfig))
}

// WithEmitter sets the emitter that turns the analysed queries into Go. The default is
// the database/sql emitter (internal/emit/databasesql), whose placeholders come from the
// dialect's metadata.
//
// Takes emitter (emit.EmitterPort) which generates the Go source, and nil is an error.
//
// Returns Option which sets the emitter.
func WithEmitter(emitter emit.EmitterPort) Option {
	return generationOption(func(collected *settings) {
		if emitter == nil {
			collected.reject("WithEmitter: emitter is nil")
			return
		}
		collected.emitter = emitter
	})
}

// WithPreset sets the vocabulary of directives, diagnostics and generated code.
//
// The default is DefaultPreset(). WithDirectivePrefixes and WithForeignDirectivePrefixes
// apply on top of it whatever the order of the options.
//
// Takes chosen (Preset) which is the preset to use, and New validates it.
//
// Returns Option which sets the preset.
func WithPreset(chosen Preset) Option {
	return generationOption(func(collected *settings) {
		collected.preset = chosen
	})
}

// WithDirectivePrefixes sets the canonical prefix used in diagnostics and the aliases
// accepted in SQL comments.
//
// Takes canonical (string) which is the canonical prefix, such as sgl.
// Takes aliases (...string) which are further prefixes accepted as synonyms.
//
// Returns AnalysisOption which sets the prefixes. New rejects an invalid or repeated
// prefix with ErrInvalidPrefix.
func WithDirectivePrefixes(canonical string, aliases ...string) AnalysisOption {
	return func(collected *settings) {
		collected.directives = &Directives{
			Canonical:        canonical,
			Aliases:          slices.Clone(aliases),
			Foreign:          nil,
			RequireCanonical: false,
		}
	}
}

// WithForeignDirectivePrefixes sets the prefixes that belong to another tool, replacing
// the preset's. A directive written with one is reported with a Q051 warning rather than
// parsed.
//
// Takes prefixes (...string) which replaces the foreign prefix list. An empty list clears
// it.
//
// Returns AnalysisOption which sets the foreign prefixes.
func WithForeignDirectivePrefixes(prefixes ...string) AnalysisOption {
	return func(collected *settings) {
		collected.foreign = slices.Clone(prefixes)
		collected.foreignSet = true
	}
}

// WithTypeOverrides adds SQL-to-Go type overrides, for a SQL type or for one column.
//
// They rank below go_type column directives and above the preset's type slots and the
// emitter's and built-in defaults. A column override that names no column of the schema
// is reported as a Q037 error diagnostic.
//
// Takes overrides (...TypeOverride) which are appended to any set before. New copies
// them, their struct tags and element choice included, so a later change to them does not
// reach the generator.
//
// Returns Option which adds the overrides. New rejects with ErrInvalidConfig an override
// that names both or neither of a SQL type and a column, a malformed column reference, or
// no Go type name.
func WithTypeOverrides(overrides ...TypeOverride) Option {
	return generationOption(func(collected *settings) {
		collected.typeOverrides = append(collected.typeOverrides, overrides...)
	})
}

// WithPackageNames specifies package names for Go types whose import paths imply a
// different name. Generated imports use the supplied names.
//
// Takes names (map[string]string) which maps import paths to the names their packages
// declare, and it is copied, and later calls add to it.
//
// Returns Option which adds the names. New rejects with ErrInvalidConfig an entry whose
// path is not a valid import path or whose name is not a Go identifier.
func WithPackageNames(names map[string]string) Option {
	return generationOption(func(collected *settings) {
		for importPath, name := range names {
			switch {
			case !gotypes.IsImportPath(importPath):
				collected.reject("package name for %q: the path is not a valid import path", importPath)
			case !preset.IsDeclarableName(name):
				collected.reject("package name %q for %q is not a Go identifier", name, importPath)
			default:
				if collected.packageNames == nil {
					collected.packageNames = make(map[string]string, len(names))
				}
				collected.packageNames[importPath] = name
			}
		}
	})
}

// WithCustomFunctions declares SQL functions the dialect does not know, such as those of
// a loadable extension.
//
// Takes functions (...CustomFunction) which are appended to any declared before. New
// copies them, their arguments included, so a later change to them does not reach the
// generator.
//
// Returns AnalysisOption which adds the functions.
func WithCustomFunctions(functions ...CustomFunction) AnalysisOption {
	return func(collected *settings) {
		collected.customFunctions = append(collected.customFunctions, functions...)
	}
}

// WithSchemaSource builds the catalogue from an external schema source.
//
// The generator works on a copy, excludes runtime tables and resolves view definitions
// before query analysis.
//
// Takes source (schema.SchemaSourcePort) which builds the catalogue and must be non-nil.
//
// Returns AnalysisOption which sets the schema source.
func WithSchemaSource(source schema.SchemaSourcePort) AnalysisOption {
	return func(collected *settings) {
		if source == nil {
			collected.reject("WithSchemaSource: source is nil")
			return
		}
		collected.schemaSource = source
	}
}

// WithExternalSchemaFiles configures the reader factory for external schema files.
//
// Takes open (schema.DDLFilesPort) which opens a DDL reader for the requested path.
//
// Returns AnalysisOption which installs open or rejects a nil opener.
func WithExternalSchemaFiles(open schema.DDLFilesPort) AnalysisOption {
	return func(collected *settings) {
		if open == nil {
			collected.reject("WithExternalSchemaFiles: open is nil")
			return
		}
		collected.externalSchemas = open
	}
}

// WithRuntimeTables excludes migration and seed runtime tables from a schema source's
// catalogue.
//
// Names match without regard to schema or case. Custom backends should pass the names
// reported by Backend.Names. This option has no effect without WithSchemaSource.
//
// Takes names (...string) which replaces the default exclusion list. An empty list keeps
// every table.
//
// Returns AnalysisOption which sets the names. New rejects an empty name with
// ErrInvalidConfig.
func WithRuntimeTables(names ...string) AnalysisOption {
	return func(collected *settings) {
		if slices.Contains(names, "") {
			collected.reject("WithRuntimeTables: a table name is empty")
			return
		}
		collected.runtimeTables = slices.Clone(names)
	}
}

// WithLogger sets the logger a run logs through when its context carries none. A logger
// bound with ContextWithLogger wins, and without either a run logs through
// slog.Default().
//
// Takes logger (*slog.Logger) which receives log records, or is nil to keep the default.
//
// Returns AnalysisOption which sets the logger.
func WithLogger(logger *slog.Logger) AnalysisOption {
	return func(collected *settings) {
		collected.logger = logger
	}
}

// WithObserver sets the observer that receives a span for each stage of every run, for
// tracing and metrics. Without it a run reports to the observer carried by its context
// (see observe.ContextWithObserver), or to none.
//
// Takes observer (observe.ObserverPort) which receives stage spans, or is nil to keep the
// default.
//
// Returns AnalysisOption which sets the observer.
func WithObserver(observer observe.ObserverPort) AnalysisOption {
	return func(collected *settings) {
		collected.observer = observer
	}
}

// WithClock sets the clock that times each run for the trace log. The default is
// observe.SystemClock.
//
// Takes clock (observe.Clock) which supplies the time, or is nil to keep the default.
//
// Returns AnalysisOption which sets the clock.
func WithClock(clock observe.Clock) AnalysisOption {
	return func(collected *settings) {
		collected.clock = clock
	}
}

// WithMaxFileBytes caps the size of each migration, declared schema and query file.
//
// A larger file stops the run with an error wrapping ErrFileTooLarge. The default is 4
// MiB, and the cap may be at most 1 TiB.
//
// Takes limit (int64) which sets the maximum file size in bytes, from 1 byte to 1 TiB.
//
// Returns AnalysisOption which sets the cap.
func WithMaxFileBytes(limit int64) AnalysisOption {
	return func(collected *settings) {
		if limit <= 0 {
			collected.reject("WithMaxFileBytes: limit must be positive, got %d", limit)
			return
		}
		if limit > sqlfile.MaxFileBytesCeiling {
			collected.reject("WithMaxFileBytes: limit must be at most %d, got %d", sqlfile.MaxFileBytesCeiling, limit)
			return
		}
		collected.limits.MaxFileBytes = limit
	}
}

// WithMaxTotalBytes caps the bytes one run reads across all migration, declared schema
// and query files.
//
// Reading past the cap stops the run with an error wrapping ErrLimit. Files are read and
// processed one at a time, so the cap bounds the input, not the memory held at once. The
// default is 64 MiB.
//
// Takes limit (int64) which sets the positive total byte limit.
//
// Returns AnalysisOption which sets the cap.
func WithMaxTotalBytes(limit int64) AnalysisOption {
	return func(collected *settings) {
		if limit <= 0 {
			collected.reject("WithMaxTotalBytes: limit must be positive, got %d", limit)
			return
		}
		collected.limits.MaxTotalBytes = limit
	}
}

// WithMaxFiles caps the entries in the migration, declared schema and query directories.
//
// A larger directory stops the run with an error wrapping ErrLimit. The default is
// 10,000.
//
// Takes limit (int) which sets the positive limit on directory entries.
//
// Returns AnalysisOption which sets the cap.
func WithMaxFiles(limit int) AnalysisOption {
	return func(collected *settings) {
		if limit <= 0 {
			collected.reject("WithMaxFiles: limit must be positive, got %d", limit)
			return
		}
		collected.limits.MaxFiles = limit
	}
}

// WithMaxQueries caps the queries one run analyses, counting every query block of the
// query files, one whose header is malformed included.
//
// More stop the run with an error wrapping ErrLimit. The default is 100,000.
//
// Takes limit (int) which sets the positive limit on query blocks.
//
// Returns AnalysisOption which sets the cap.
func WithMaxQueries(limit int) AnalysisOption {
	return func(collected *settings) {
		if limit <= 0 {
			collected.reject("WithMaxQueries: limit must be positive, got %d", limit)
			return
		}
		collected.limits.MaxQueries = limit
	}
}

// WithMaxDiagnostics caps the diagnostics one run reports.
//
// The diagnostics past the cap are left out and summarised in one Q066 diagnostic at the
// highest severity among them, so a run whose errors were left out still fails. The
// default is 10,000.
//
// Takes limit (int) which sets the positive limit on diagnostics.
//
// Returns AnalysisOption which sets the cap.
func WithMaxDiagnostics(limit int) AnalysisOption {
	return func(collected *settings) {
		if limit <= 0 {
			collected.reject("WithMaxDiagnostics: limit must be positive, got %d", limit)
			return
		}
		collected.limits.MaxDiagnostics = limit
	}
}

// WithSkipFailingQueries enables generation of queries without their own error
// diagnostics.
//
// Result.Partial identifies partial output, while Result.Err retains the errors.
// Migration failures and package-wide errors still stop generation.
//
// Returns Option which sets the behaviour.
func WithSkipFailingQueries() Option {
	return generationOption(func(collected *settings) {
		collected.skipFailingQueries = true
	})
}

// cloneTypeOverrides deep-copies overrides, including struct tags and element
// nullability.
//
// Takes overrides ([]TypeOverride) which are the overrides to copy.
//
// Returns []gotypes.TypeOverride which shares nothing with overrides, or nil for none.
func cloneTypeOverrides(overrides []TypeOverride) []gotypes.TypeOverride {
	if overrides == nil {
		return nil
	}
	cloned := make([]gotypes.TypeOverride, len(overrides))
	for index, override := range overrides {
		override.StructTags = maps.Clone(override.StructTags)
		if override.NonNullElements != nil {
			override.NonNullElements = new(*override.NonNullElements)
		}
		cloned[index] = override
	}
	return cloned
}

// cloneCustomFunctions copies custom function declarations deeply, including each one's
// arguments.
//
// Takes functions ([]CustomFunction) which are the declarations to copy.
//
// Returns []sqlmodel.CustomFunctionConfig which shares nothing with functions, or nil for
// none.
func cloneCustomFunctions(functions []CustomFunction) []sqlmodel.CustomFunctionConfig {
	if functions == nil {
		return nil
	}
	cloned := make([]sqlmodel.CustomFunctionConfig, len(functions))
	for index, function := range functions {
		function.Arguments = slices.Clone(function.Arguments)
		cloned[index] = function
	}
	return cloned
}

// WithNullabilityOverrides sets column or SQL-type collection element nullability.
//
// Takes overrides (...sqlanalysis.NullabilityOverride) which name a column or SQL type.
//
// Returns AnalysisOption which applies those declarations.
func WithNullabilityOverrides(overrides ...sqlanalysis.NullabilityOverride) AnalysisOption {
	return func(s *settings) {
		for _, override := range overrides {
			s.typeOverrides = append(s.typeOverrides, TypeOverride{
				Column: override.Column, SQLTypeName: override.SQLTypeName, NonNullElements: new(override.NonNullElements),
				GoName: "", GoPackage: "", StructTags: nil,
			})
		}
	}
}

// WithCanonicalPrefixHints requests a hint when a query uses an alias directive prefix.
//
// Takes enabled (bool) which enables the setting.
//
// Returns AnalysisOption which applies the SQL policy.
func WithCanonicalPrefixHints(enabled bool) AnalysisOption {
	return func(s *settings) { s.preset.Directives.RequireCanonical = enabled }
}

// WithNonNullElements sets the default nullability of SQL collection elements.
//
// Takes enabled (bool) which enables the setting.
//
// Returns AnalysisOption which applies the SQL policy.
func WithNonNullElements(enabled bool) AnalysisOption {
	return func(s *settings) { s.preset.NonNullElements = enabled }
}
