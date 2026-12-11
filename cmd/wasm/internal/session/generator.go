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

package session

import (
	"fmt"
	"io/fs"
	"path"
	"testing/fstest"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/assemble"
	"seagull.sh/seagull/sdk/observe"
	"seagull.sh/seagull/sdk/schema/schema_source_files"
)

// schemaRoot qualifies declared SQL paths so a query with the same basename receives its
// own source location. Request filenames cannot contain a colon.
const schemaRoot = "project:"

// generator is one database ready for generation, with its generator and the input it
// reads.
type generator struct {
	// generator generates, vets and catalogues the database's SQL.
	generator *seagull.Generator

	// input names the migrations and queries within the in-memory file system.
	input seagull.Input
}

// newGenerator builds a generator with project settings and playground limits.
//
// Generation logs through the run's context. Only recovered panic stacks are logged at
// warning level or above.
//
// Takes resolved (*project) which holds the configuration.
// Takes filesystem (fstest.MapFS) which holds the project's files.
// Takes observer (observe.ObserverPort) which receives the generator's stage spans.
//
// Returns *generator which is ready to run.
// Returns error when the dialect, driver, preset, overrides or limits cannot be used.
func newGenerator(resolved *project, filesystem fstest.MapFS, observer observe.ObserverPort) (*generator, error) {
	database := resolved.database
	options, built, err := assemble.Options(resolved.loaded, database, assemble.Factories{Dialects: nil, Emitters: nil})
	if err != nil {
		return nil, err
	}
	options = append(options,
		seagull.WithObserver(observer),
		seagull.WithMaxFiles(MaxFiles),
		seagull.WithMaxFileBytes(MaxFileBytes),
		seagull.WithMaxQueries(maxQueries),
	)
	var schemaFiles fstest.MapFS
	if database.SchemaPath != "" || database.ExternalSchemas != "" {
		schemaFiles = prefixedFS(filesystem)
	}
	var externalFilesystem fs.FS
	externalDirectory := ""
	if database.ExternalSchemas != "" {
		externalFilesystem = schemaFiles
		externalDirectory = path.Join(schemaRoot, database.ExternalSchemas)
	}
	if database.SchemaPath != "" {
		source := schema_source_files.New(schemaFiles, path.Join(schemaRoot, database.SchemaPath), built)
		options = append(options, seagull.WithSchemaSource(source), seagull.WithRuntimeTables())
	}
	if resolved.skipFailingQueries {
		options = append(options, seagull.WithSkipFailingQueries())
	}
	created, err := seagull.New(built, options...)
	if err != nil {
		return nil, fmt.Errorf("database %q: %w", database.Name, err)
	}
	return &generator{
		generator: created,
		input: seagull.Input{
			AnalysisInput: seagull.AnalysisInput{
				Migrations:        filesystem,
				Queries:           filesystem,
				ExternalSchemas:   externalFilesystem,
				MigrationDir:      resolved.migrations,
				QueryDir:          resolved.queries,
				ExternalSchemaDir: externalDirectory,
			},
			Package:     database.Go.Package,
			PackagePath: "",
		},
	}, nil
}

// prefixedFS indexes regular files under schemaRoot so schema diagnostics stay distinct
// from query diagnostics.
//
// Takes filesystem (fstest.MapFS) which holds the project files.
//
// Returns fstest.MapFS which shares the original file entries under prefixed paths.
func prefixedFS(filesystem fstest.MapFS) fstest.MapFS {
	prefixed := make(fstest.MapFS, len(filesystem))
	for name, file := range filesystem {
		if file.Mode.IsRegular() {
			prefixed[path.Join(schemaRoot, name)] = file
		}
	}
	return prefixed
}
