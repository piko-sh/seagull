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

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Seed supplies catalogue inputs before replay so view and function definitions can use
// them.
type Seed struct {
	// CustomFunctions declares functions the dialect does not know. They must have passed
	// ValidateCustomFunctions.
	CustomFunctions []sqlmodel.CustomFunctionConfig

	// ColumnOverrides holds the configured type overrides, and those naming a column set its
	// Go type before any view over it is analysed, so the view's column carries it too.
	ColumnOverrides []sqlmodel.ColumnOverride

	// ExternalDDL holds analysis-only DDL that marks its tables, views and enums external.
	ExternalDDL []schema.DDLScript
}

// MigrationCatalogueProvider builds a schema catalogue by reading migration SQL files and
// replaying their DDL statements. The pipeline uses it when the generator has no schema
// source, and its BuildCatalogue returns a fresh catalogue the caller owns.
type MigrationCatalogueProvider struct {
	// bound holds the SQL dialect and metadata shared across replay.
	bound *dialect.AnalysisDialect

	// fileReader holds the filesystem access adapter.
	fileReader sqlfile.FileReader

	// directory holds the path to the migration files.
	directory string

	// prefixes holds the directive prefixes recognised in migration comments.
	prefixes namespace.Set

	// seed holds what the catalogue starts with ahead of the migrations.
	seed Seed
}

// NewMigrationCatalogueProvider creates a catalogue provider that reads migration files
// from the given directory.
//
// Takes bound (*dialect.AnalysisDialect) which parses SQL and interprets DDL.
// Takes fileReader (sqlfile.FileReader) which provides filesystem access.
// Takes directory (string) which is the path to the migration files.
// Takes prefixes (namespace.Set) which names the directive prefixes recognised in
// migration comments.
// Takes seed (Seed) which holds the custom functions and column overrides the catalogue
// starts with.
//
// Returns *MigrationCatalogueProvider which is ready to build catalogues.
func NewMigrationCatalogueProvider(
	bound *dialect.AnalysisDialect,
	fileReader sqlfile.FileReader,
	directory string,
	prefixes namespace.Set,
	seed Seed,
) *MigrationCatalogueProvider {
	return &MigrationCatalogueProvider{
		bound:      bound,
		fileReader: fileReader,
		directory:  directory,
		prefixes:   prefixes,
		seed:       seed,
	}
}

// BuildCatalogue replays external DDL, then up migrations in version order.
//
// Invalid filenames and duplicate versions produce diagnostics. A directory containing
// SQL but no up migrations is an error. A panic in the dialect while a statement is
// applied is reported as a Q070 error on the statement, and one while the dialect's
// built-in functions are read as an unlocated Q070 error.
//
// Returns *sqlmodel.Catalogue which holds the built schema state.
// Returns []diag.SourceError which holds diagnostics from replaying both sources.
// Returns error when reading migration files fails, the dialect panics while the replay
// is prepared, or the context is cancelled, wrapping its cause.
func (provider *MigrationCatalogueProvider) BuildCatalogue(
	ctx context.Context,
) (*sqlmodel.Catalogue, []diag.SourceError, error) {
	builder, prepareError := prepareReplay(ctx, provider.bound, provider.prefixes, provider.seed)
	if prepareError != nil {
		return nil, nil, fmt.Errorf("building catalogue from migrations: %w", prepareError)
	}

	externalDiagnostics, externalError := builder.applyExternalDDL(ctx, provider.seed.ExternalDDL)
	if externalError != nil {
		return nil, externalDiagnostics, externalError
	}

	listed, allDiagnostics, readError := sqlfile.ListMigrationFiles(ctx, provider.fileReader, provider.directory)
	if readError != nil {
		return nil, nil, readError
	}
	allDiagnostics = append(externalDiagnostics, allDiagnostics...)

	upMigrations, duplicateDiagnostics := upMigrationsToReplay(listed)
	allDiagnostics = append(allDiagnostics, duplicateDiagnostics...)

	for index := range upMigrations {
		if err := context.Cause(ctx); err != nil {
			return nil, allDiagnostics, fmt.Errorf("building catalogue from migrations cancelled: %w", err)
		}
		migration := upMigrations[index]
		if err := sqlfile.ReadMigrationContent(ctx, provider.fileReader, provider.directory, &migration); err != nil {
			return nil, allDiagnostics, err
		}
		if section := migration.ForeignDown; section != nil {
			allDiagnostics = append(allDiagnostics, sqlfile.ForeignDownSectionError(migration.Filename, *section))
		}
		diagnostics, err := builder.ApplyMigration(ctx, migration.Filename, migration.Content, index)
		allDiagnostics = append(allDiagnostics, diagnostics...)
		if err != nil {
			return nil, allDiagnostics, fmt.Errorf("building catalogue from migrations cancelled: %w", err)
		}
	}
	if err := context.Cause(ctx); err != nil {
		return nil, allDiagnostics, fmt.Errorf("building catalogue from migrations cancelled: %w", err)
	}

	catalogue, finishDiagnostics := finishReplay(ctx, provider.bound.Dialect, builder)
	return catalogue, append(allDiagnostics, finishDiagnostics...), nil
}

// prepareReplay builds the catalogue builder a replay applies its DDL to, holding what
// the seed adds ahead of it. A panic in the dialect while it is built is an error.
//
// Takes bound (*dialect.AnalysisDialect) which parses and interprets the DDL.
// Takes prefixes (namespace.Set) which names the directive prefixes recognised in the
// DDL's comments.
// Takes seed (Seed) which holds the custom functions and column overrides.
//
// Returns *catalogueBuilder which is ready to apply the DDL.
// Returns error when the dialect panics.
func prepareReplay(ctx context.Context, bound *dialect.AnalysisDialect, prefixes namespace.Set, seed Seed) (*catalogueBuilder, error) {
	return panicguard.RunValue(ctx, "catalogue: prepare the replay", func() (*catalogueBuilder, error) {
		prepared := newReplayBuilder(bound, prefixes)
		prepared.applySeed(seed)
		return prepared, nil
	})
}

// finishReplay returns the catalogue a replay built, with its functions completed.
//
// Each function is marked with the data access of the functions it calls and with how its
// body reads the arguments it declares no type for. A panic in the dialect while it reads
// such a body is a Q070 error at the function, and one while its built-in functions are
// read is an unlocated Q070 error.
//
// Takes engine (dialect.DialectPort) which provides the built-in functions.
// Takes builder (*catalogueBuilder) which applied the DDL.
//
// Returns *sqlmodel.Catalogue which holds the built schema state.
// Returns []diag.SourceError which holds an error for each panic, or nothing.
func finishReplay(ctx context.Context, engine dialect.DialectPort, builder *catalogueBuilder) (*sqlmodel.Catalogue, []diag.SourceError) {
	catalogue := builder.Catalogue()
	diagnostics := builder.recordArgumentReadings(ctx)
	builtins, builtinsError := panicguard.RunValue(ctx, "catalogue: read built-in functions", func() (*ast.FunctionCatalogue, error) {
		return engine.BuiltinFunctions(), nil
	})
	if builtinsError != nil {
		diagnostics = append(diagnostics, diagbuild.Unlocated(diag.CodeRecoveredPanic, diag.SeverityError,
			"reading the dialect's built-in functions: "+builtinsError.Error()))
	}
	propagateDataAccess(catalogue, builder.calledFunctions, builder.calledTableFunctions, builtins)
	return catalogue, diagnostics
}

// upMigrationsToReplay keeps the up migrations of a listing, in order, dropping each file
// that shares its version with an earlier one and reporting it.
//
// Takes listed ([]sqlfile.MigrationFile) which are the listed migrations in version
// order, up before down.
//
// Returns []sqlfile.MigrationFile which holds the up migrations to replay.
// Returns []diag.SourceError which holds an error for each dropped duplicate.
func upMigrationsToReplay(listed []sqlfile.MigrationFile) ([]sqlfile.MigrationFile, []diag.SourceError) {
	var upMigrations []sqlfile.MigrationFile
	var diagnostics []diag.SourceError
	for _, migration := range listed {
		if migration.Down {
			continue
		}
		if count := len(upMigrations); count > 0 && upMigrations[count-1].Version == migration.Version {
			diagnostics = append(diagnostics, duplicateVersionDiagnostic(upMigrations[count-1], migration))
			continue
		}
		upMigrations = append(upMigrations, migration)
	}
	return upMigrations, diagnostics
}

// duplicateVersionDiagnostic reports a migration that shares its version with an earlier
// one.
//
// Takes first (sqlfile.MigrationFile) which is the file replayed for the version.
// Takes duplicate (sqlfile.MigrationFile) which is the file that is not.
//
// Returns diag.SourceError which is the error, located at the duplicate's first line.
func duplicateVersionDiagnostic(first, duplicate sqlfile.MigrationFile) diag.SourceError {
	return diagbuild.BlockWithSuggestion(duplicate.Filename, 1, diag.CodeDuplicateMigrationVersion, diag.SeverityError,
		fmt.Sprintf("%s has version %d, as %s does; the migration runner refuses two migrations with one version, "+
			"so only %s is replayed", duplicate.Filename, duplicate.Version, first.Filename, first.Filename),
		"give "+duplicate.Filename+" the next free version")
}
