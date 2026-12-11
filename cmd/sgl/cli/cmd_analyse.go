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

package cli

import (
	"context"
	"fmt"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/assemble"
	"seagull.sh/seagull/cmd/internal/config"
	"seagull.sh/seagull/sdk/analysis"
)

// runAnalyse writes the SQL analysis document or its JSON Schema.
//
// Takes arguments ([]string) which selects the database, format or schema.
//
// Returns int which is zero on success, one for SQL errors or the exit status of a fatal
// failure.
func (inv *invocation) runAnalyse(ctx context.Context, arguments []string) int {
	flags := inv.newFlags("analyse", "analyse [--format json] [--database name] [--schema]")
	schema := flags.Bool("schema", false, "print the analysis JSON Schema")
	database := flags.String(databaseFlag, inv.database, "analyse only the named database")
	format := flags.String("format", formatJSON, "output format: json")
	positional, status, proceed := flags.parse(arguments)
	if !proceed {
		return status
	}
	if len(positional) > 0 {
		return inv.fail(usageError("analyse takes no arguments; got %q", positional[0]))
	}
	if *format != formatJSON {
		return inv.fail(usageError("unknown --format %q: want json", *format))
	}
	if *schema {
		if _, err := inv.streams.Stdout.Write(analysis.JSONSchema()); err != nil {
			return inv.fail(err)
		}
		return exitOK
	}
	loaded, err := inv.readProject(*database, true)
	if err != nil {
		return inv.fail(err)
	}
	databases := make([]analysis.Database, 0, len(loaded.databases))
	status = exitOK
	for _, db := range loaded.databases {
		facts, err := inv.analyseDatabase(ctx, loaded, db)
		if err != nil {
			return inv.fail(fmt.Errorf("database %q: %w", db.Name, err))
		}
		if facts.Err() != nil {
			status = exitFindings
		}
		databases = append(databases, analysis.Database{Name: db.Name, Dialect: db.Dialect, Analysis: facts})
	}
	if err := analysis.WriteJSON(inv.streams.Stdout, databases); err != nil {
		return inv.fail(err)
	}
	return status
}

// analyseDatabase analyses one configured database from migrations or its live source.
//
// Takes loaded (*project) which locates the configuration.
// Takes database (*config.Database) which names the dialect and inputs.
//
// Returns *analysis.Analysis which holds the SQL facts and findings.
// Returns error when a source cannot be opened or the run cannot finish.
func (inv *invocation) analyseDatabase(ctx context.Context, loaded *project, database *config.Database) (*analysis.Analysis, error) {
	built, err := inv.buildDialect(database)
	if err != nil {
		return nil, err
	}
	input, err := inv.analysisInput(loaded, database, true)
	if err != nil {
		return nil, err
	}
	options := append(assemble.AnalysisOptions(loaded.config, database), seagull.WithLogger(inv.generatorLogger))
	dsn, dir, err := inv.schemaConnection(loaded, database, sessionOptions{})
	if err != nil {
		return nil, err
	}
	if dsn != "" {
		info := built.Info()
		anchored := anchorDSN(info.Family, dsn, dir)
		if err := inv.requireSchemaFile(info.Family, anchored); err != nil {
			return nil, err
		}
		source, connection, err := inv.schemaSource(ctx, database, built, info.Family, anchored)
		if err != nil {
			return nil, err
		}
		defer func() { _ = connection.Close() }()
		options = append(options, seagull.WithSchemaSource(source), seagull.WithRuntimeTables(bookkeepingTables(database, &info, inv.settings.backends)...))
	} else if database.SchemaPath != "" {
		source, err := inv.declaredSource(loaded, database, built)
		if err != nil {
			return nil, err
		}
		options = append(options, seagull.WithSchemaSource(source), seagull.WithRuntimeTables())
	} else if err := inv.requireMigrationDirectory(loaded, database); err != nil {
		return nil, err
	}
	analyser, err := seagull.NewAnalyser(built, options...)
	if err != nil {
		return nil, usageError("%w", err)
	}
	return analyser.Analyse(ctx, input)
}
