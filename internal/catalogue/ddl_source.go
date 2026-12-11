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
	"errors"
	"fmt"
	"io/fs"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/sqlmodel"
)

// ErrNoDialect reports a DDL source made without a dialect to replay its DDL with.
var ErrNoDialect = errors.New("DDL source has no dialect")

// DDLSource builds a catalogue from DDL texts in reader order.
//
// Only objects declared in those texts are recorded, and they carry no migration origin.
//
// The declared-files source and the live SQLite source both use DDL replay.
type DDLSource struct {
	// engine parses and interprets the DDL.
	engine dialect.DialectPort

	// reader reads the DDL.
	reader schema.DDLReaderPort
}

var _ schema.DDLSourcePort = (*DDLSource)(nil)

// NewDDLSource creates a source that replays the DDL a reader states.
//
// Takes engine (dialect.DialectPort) which parses and interprets the DDL.
// Takes reader (schema.DDLReaderPort) which reads the DDL.
//
// Returns *DDLSource which builds catalogues. BuildCatalogue fails when engine is nil.
func NewDDLSource(engine dialect.DialectPort, reader schema.DDLReaderPort) *DDLSource {
	return &DDLSource{engine: engine, reader: reader}
}

// SchemaDescription names the source in diagnostics.
//
// Returns string which identifies the source.
func (source *DDLSource) SchemaDescription() string { return source.reader.SchemaDescription() }

// ReadDDL reads the source's DDL.
//
// Takes open (schema.OpenFiles) which supplies the run's bounded file reader.
//
// Returns []schema.DDLScript which holds the scripts in the order they apply.
// Returns error when the reader fails.
func (source *DDLSource) ReadDDL(ctx context.Context, open schema.OpenFiles) ([]schema.DDLScript, error) {
	return source.reader.ReadDDL(ctx, open)
}

// BuildCatalogue replays the source's DDL onto an empty catalogue.
//
// Returns *sqlmodel.Catalogue which holds the schema the DDL states.
// Returns []diag.SourceError which holds the replay's diagnostics.
// Returns error when the source has no dialect, the DDL cannot be read, the dialect
// panics while the replay is prepared, or the context is cancelled.
func (source *DDLSource) BuildCatalogue(ctx context.Context) (*sqlmodel.Catalogue, []diag.SourceError, error) {
	if source.engine == nil {
		return nil, nil, fmt.Errorf("building catalogue: %w", ErrNoDialect)
	}
	scripts, err := source.reader.ReadDDL(ctx, func(filesystem fs.FS) sqlfile.FileReader {
		return sqlfile.NewFSReader(filesystem, 0, 0).WithBudget(sqlfile.NewByteBudget(sqlfile.DefaultMaxTotalBytes))
	})
	if err != nil {
		return nil, nil, err
	}
	return ReplayDDL(ctx, dialect.ForAnalysis(source.engine), scripts, namespace.Default(),
		Seed{CustomFunctions: nil, ColumnOverrides: nil, ExternalDDL: nil})
}

// ReplayDDL builds a catalogue by applying external DDL before declared DDL.
//
// Objects created by either source have no migration origin.
//
// Takes bound (*dialect.AnalysisDialect) which parses and interprets the DDL.
// Takes scripts ([]schema.DDLScript) which hold the DDL in the order it applies.
// Takes prefixes (namespace.Set) which names the directive prefixes recognised in the
// DDL's comments.
// Takes seed (Seed) which holds custom functions, column overrides and external DDL.
//
// Returns *sqlmodel.Catalogue which holds the schema the DDL states.
// Returns []diag.SourceError which holds the replay's diagnostics.
// Returns error when the dialect panics while the replay is prepared, or the context is
// cancelled, wrapping its cause.
func ReplayDDL(
	ctx context.Context,
	bound *dialect.AnalysisDialect,
	scripts []schema.DDLScript,
	prefixes namespace.Set,
	seed Seed,
) (*sqlmodel.Catalogue, []diag.SourceError, error) {
	builder, err := prepareReplay(ctx, bound, prefixes, seed)
	if err != nil {
		return nil, nil, fmt.Errorf("building catalogue from DDL: %w", err)
	}
	diagnostics, externalError := builder.applyExternalDDL(ctx, seed.ExternalDDL)
	if externalError != nil {
		return nil, diagnostics, externalError
	}
	builder.withoutOrigins = true
	for index, script := range scripts {
		applied, applyError := builder.ApplyMigration(ctx, script.Name, []byte(script.Text), index)
		diagnostics = append(diagnostics, applied...)
		if applyError != nil {
			return nil, diagnostics, fmt.Errorf("building catalogue from DDL cancelled: %w", applyError)
		}
	}
	if cause := context.Cause(ctx); cause != nil {
		return nil, diagnostics, fmt.Errorf("building catalogue from DDL cancelled: %w", cause)
	}
	catalogue, finishDiagnostics := finishReplay(ctx, bound.Dialect, builder)
	return catalogue, append(diagnostics, finishDiagnostics...), nil
}
