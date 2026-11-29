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

package seagull

import (
	"log/slog"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/observe"
)

// WithEmitter sets the emitter that turns the analysed queries into Go.
//
// The built-in emitters are the providers under sdk/emit:
//
//   - emit_driver_databasesql, the default, for database/sql with placeholders from the
//     dialect's metadata.
//   - emit_driver_pgx for pgx/v5's native interfaces.
//   - emit_driver_clickhouse for the native clickhouse-go/v2 driver.
//
// Each one's New returns the emitter to pass here. An emitter of your own implements
// sdk/emit's EmitterPort, and emit_kit and emit_testkit help write and check one.
//
// Takes emitter (emit.EmitterPort) which generates the Go source. A nil emitter is an
// error.
//
// Returns Option which sets the emitter.
func WithEmitter(emitter emit.EmitterPort) Option {
	return app.WithEmitter(emitter)
}

// WithPreset sets the vocabulary of directives, diagnostics and generated code.
//
// The default is DefaultPreset(). WithDirectivePrefixes and WithForeignDirectivePrefixes
// apply on top of it whatever the order of the options.
//
// Takes chosen (Preset) which is the preset to use. New validates it.
//
// Returns Option which sets the preset.
func WithPreset(chosen Preset) Option {
	return app.WithPreset(chosen)
}

// WithDirectivePrefixes replaces the canonical directive prefix and its accepted aliases.
//
// New rejects invalid or repeated prefixes with ErrInvalidPrefix.
//
// Takes canonical (string) which names the prefix used in diagnostics.
// Takes aliases (...string) which lists other accepted prefixes.
//
// Returns AnalysisOption which applies the prefixes.
func WithDirectivePrefixes(canonical string, aliases ...string) AnalysisOption {
	return app.WithDirectivePrefixes(canonical, aliases...)
}

// WithForeignDirectivePrefixes replaces the prefixes reserved for other tools.
//
// Analysis reports a Q051 warning for directives with these prefixes.
//
// Takes prefixes (...string) which lists foreign prefixes, or clears the list when empty.
//
// Returns AnalysisOption which sets the foreign prefixes.
func WithForeignDirectivePrefixes(prefixes ...string) AnalysisOption {
	return app.WithForeignDirectivePrefixes(prefixes...)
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
	return app.WithTypeOverrides(overrides...)
}

// WithPackageNames specifies package names for Go types whose import paths imply a
// different name. Generated imports use the supplied names.
//
// Takes names (map[string]string) which maps import paths to the names their packages
// declare. It is copied, and later calls add to it.
//
// Returns Option which adds the names. New rejects with ErrInvalidConfig an entry whose
// path is not a valid import path or whose name is not a Go identifier.
func WithPackageNames(names map[string]string) Option {
	return app.WithPackageNames(names)
}

// WithCustomFunctions declares additional SQL functions for analysis.
//
// New copies the declarations and their argument lists. Later changes do not affect the
// generator.
//
// Takes functions (...CustomFunction) which lists declarations to append to those already
// configured.
//
// Returns AnalysisOption which adds the functions.
func WithCustomFunctions(functions ...CustomFunction) AnalysisOption {
	return app.WithCustomFunctions(functions...)
}

// WithSchemaSource builds the catalogue from an external source instead of replaying
// migrations.
//
// The providers in sdk/schema read declared SQL files and live PostgreSQL or SQLite
// databases. Analysis copies the catalogue, filters configured runtime tables and
// resolves views before analysing queries.
//
// Takes source (SchemaSourcePort) which provides the schema and must be non-nil.
//
// Returns AnalysisOption which sets the schema source.
func WithSchemaSource(source SchemaSourcePort) AnalysisOption {
	return app.WithSchemaSource(source)
}

// WithRuntimeTables selects tables to exclude from an external schema source.
//
// Names match regardless of case or schema. By default, the filter uses sdk/migrate's
// default bookkeeping table names. For a custom backend or namespace, pass the table
// names from Backend.Names. New rejects an empty name with ErrInvalidConfig.
//
// Takes names (...string) which replaces the exclusion list, or clears it when no names
// are supplied.
//
// Returns AnalysisOption which configures the schema source filter.
func WithRuntimeTables(names ...string) AnalysisOption {
	return app.WithRuntimeTables(names...)
}

// WithLogger sets the fallback logger for runs without a context logger.
//
// Takes logger (*slog.Logger) which receives log records, or is nil to use
// slog.Default().
//
// Returns AnalysisOption which sets the logger.
func WithLogger(logger *slog.Logger) AnalysisOption {
	return app.WithLogger(logger)
}

// WithObserver sets the observer for stage spans, overriding any context observer.
//
// Takes observer (observe.ObserverPort) which receives the spans, or is nil to use the
// context observer if present.
//
// Returns AnalysisOption which sets the observer.
func WithObserver(observer observe.ObserverPort) AnalysisOption {
	return app.WithObserver(observer)
}

// WithClock selects the clock used to log elapsed generation time.
//
// Takes clock (observe.Clock) which supplies the time, or is nil to use the system clock.
//
// Returns AnalysisOption which sets the clock.
func WithClock(clock observe.Clock) AnalysisOption {
	return app.WithClock(clock)
}

// WithMaxFileBytes limits each migration, declared schema file and query file.
//
// Reading a larger file fails with an error wrapping ErrFileTooLarge. The default is 4
// MiB, and the cap may be at most 1 TiB.
//
// Takes limit (int64) which sets the positive per-file limit in bytes.
//
// Returns AnalysisOption which sets the per-file limit.
func WithMaxFileBytes(limit int64) AnalysisOption {
	return app.WithMaxFileBytes(limit)
}

// WithMaxTotalBytes limits the total migration, declared schema and query bytes read in
// one run.
//
// Exceeding the limit fails with an error wrapping ErrLimit. The default is 64 MiB.
//
// Takes limit (int64) which sets a positive byte budget.
//
// Returns AnalysisOption which sets the total input limit.
func WithMaxTotalBytes(limit int64) AnalysisOption {
	return app.WithMaxTotalBytes(limit)
}

// WithMaxFiles limits entries in each migration, declared schema or query directory.
//
// A larger directory fails with an error wrapping ErrLimit. The default is 10,000.
//
// Takes limit (int) which sets a positive entry limit.
//
// Returns AnalysisOption which sets the directory limit.
func WithMaxFiles(limit int) AnalysisOption {
	return app.WithMaxFiles(limit)
}

// WithMaxQueries limits query blocks per run, including blocks with malformed headers.
//
// Exceeding the limit fails with an error wrapping ErrLimit. The default is 100,000.
//
// Takes limit (int) which sets a positive query limit.
//
// Returns AnalysisOption which sets the query limit.
func WithMaxQueries(limit int) AnalysisOption {
	return app.WithMaxQueries(limit)
}

// WithMaxDiagnostics caps the diagnostics a run reports.
//
// Q066 summarises omitted diagnostics at their highest severity, so an omitted error
// still fails the run. The default is 10,000.
//
// Takes limit (int) which sets a positive diagnostic limit.
//
// Returns AnalysisOption which sets the diagnostic limit.
func WithMaxDiagnostics(limit int) AnalysisOption {
	return app.WithMaxDiagnostics(limit)
}

// WithSkipFailingQueries enables generation of queries without their own error
// diagnostics.
//
// Result.Partial identifies partial output, while Result.Err retains the errors.
// Migration failures and package-wide errors still stop generation.
//
// Returns Option which sets the behaviour.
func WithSkipFailingQueries() Option {
	return app.WithSkipFailingQueries()
}

// WithNullabilityOverrides sets element nullability for individual columns or SQL types.
//
// Takes overrides (...NullabilityOverride) which names each target and its element
// nullability.
//
// Returns AnalysisOption which applies the overrides.
func WithNullabilityOverrides(overrides ...NullabilityOverride) AnalysisOption {
	return app.WithNullabilityOverrides(overrides...)
}

// WithCanonicalPrefixHints requests a hint when a query uses an alias directive prefix.
//
// Takes enabled (bool) which enables the setting.
//
// Returns AnalysisOption which applies the SQL policy.
func WithCanonicalPrefixHints(enabled bool) AnalysisOption {
	return app.WithCanonicalPrefixHints(enabled)
}

// WithNonNullElements sets the default nullability of SQL collection elements.
//
// Takes enabled (bool) which enables the setting.
//
// Returns AnalysisOption which applies the SQL policy.
func WithNonNullElements(enabled bool) AnalysisOption {
	return app.WithNonNullElements(enabled)
}
