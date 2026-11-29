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

package cli_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/cmd/sgl/cli"
	"seagull.sh/seagull/cmd/sgl/internal/clitest"
	"seagull.sh/seagull/sdk/analysis"
	"seagull.sh/seagull/sdk/emit"
)

func TestAnalyseReadsSQLWithoutBuildingAnEmitter(t *testing.T) {
	t.Parallel()
	project := clitest.NewProject(t)
	project.Write("sgl.yaml", `databases:
  - name: notes
    dialect: sqlite
    migrations: migrations
    queries: queries
    go:
      package: invalid-name
      driver: unavailable
      types:
        overrides:
          - column: notes.id
            go: private.example/types.OnlyForGo
            struct_tags: {private: generation_only}
  - name: second
    dialect: sqlite
    migrations: migrations
    queries: queries
`)
	project.Write("migrations/001_notes.up.sql", "CREATE TABLE notes(id integer PRIMARY KEY);")
	query := "-- sgl.query(GetNote, one)\nSELECT id FROM notes WHERE id = ?;"
	project.Write("queries/notes.sql", query)
	options := []cli.Option{cli.WithEmitter("unavailable", func(*cli.EmitterRequest) (emit.EmitterPort, error) {
		return nil, errors.New("analysis called the emitter")
	})}
	result := project.RunWith(t.Context(), options, "analyse", "--format", "json", "--database", "notes")
	requireCode(t, result, 0)
	var doc struct {
		Version   int
		Databases []struct {
			Name     string
			Analysis struct {
				Queries     []struct{ Statement, SQL string }
				Diagnostics []json.RawMessage
				Catalogue   json.RawMessage
			}
		}
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &doc))
	require.Equal(t, analysis.Version, doc.Version)
	require.Len(t, doc.Databases, 1)
	db := doc.Databases[0]
	require.Equal(t, "notes", db.Name)
	require.NotEmpty(t, db.Analysis.Catalogue)
	require.Empty(t, db.Analysis.Diagnostics)
	require.Len(t, db.Analysis.Queries, 1)
	require.Equal(t, "SELECT", db.Analysis.Queries[0].Statement)
	require.Contains(t, db.Analysis.Queries[0].SQL, query)
	require.NotContains(t, result.Stdout, "OnlyForGo")
	require.NotContains(t, result.Stdout, "generation_only")
	require.NotContains(t, result.Stdout, "go_type_override")
	require.NotContains(t, result.Stdout, "struct_tags")
	project.Write("queries/notes.sql", "-- sgl.query(Missing, one, readonly: maybe)\nSELECT typo FROM notes;")
	result = project.Run("analyse")
	requireCode(t, result, 1)
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &doc))
	require.Len(t, doc.Databases, 2)
	require.Equal(t, "notes", doc.Databases[0].Name)
	require.Equal(t, "second", doc.Databases[1].Name)
	require.NotEmpty(t, doc.Databases[0].Analysis.Diagnostics)
	requireCode(t, project.Run("analyse", "--format", "sarif"), 2)
	requireCode(t, project.Run("analyse", "extra"), 2)
	requireCode(t, project.Run("vet"), 2)
}

func TestAnalyseSchemaNeedsNoProject(t *testing.T) {
	t.Parallel()
	result := clitest.NewProject(t).Run("analyse", "--schema")
	requireCode(t, result, 0)
	require.JSONEq(t, string(analysis.JSONSchema()), result.Stdout)
}

func TestAnalyseResolvesSchemaRelativeToNestedConfig(t *testing.T) {
	t.Parallel()
	project := clitest.NewProject(t)
	project.Write("nested/sgl.yaml", "databases:\n  - name: notes\n    dialect: sqlite\n    schema_path: ddl/notes.sql\n    queries: sql\n")
	project.Write("nested/ddl/notes.sql", "CREATE TABLE notes (id integer PRIMARY KEY, label text NOT NULL);")
	project.Write("nested/sql/read.sql", "-- sgl.query(Labels, many)\nSELECT label FROM notes;")
	result := project.Run("-c", "nested/sgl.yaml", "analyse", "--format", "json")
	requireCode(t, result, 0)
	var doc struct {
		Databases []struct {
			Analysis struct {
				Diagnostics []json.RawMessage
				Queries     []struct {
					Output []struct {
						Name     string
						Nullable bool
						Type     struct {
							Engine string `json:"engine_name"`
						} `json:"sql_type"`
					} `json:"output_columns"`
				}
			}
		}
	}
	require.NoError(t, json.Unmarshal([]byte(result.Stdout), &doc))
	require.Len(t, doc.Databases, 1)
	facts := doc.Databases[0].Analysis
	require.Empty(t, facts.Diagnostics)
	require.Len(t, facts.Queries, 1)
	require.Len(t, facts.Queries[0].Output, 1)
	column := facts.Queries[0].Output[0]
	require.Equal(t, "label", column.Name)
	require.Equal(t, "text", column.Type.Engine)
	require.False(t, column.Nullable)
}
