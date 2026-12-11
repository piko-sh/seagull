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

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExternalSchemasConfigParsingAndValidation(t *testing.T) {
	t.Parallel()

	t.Run("parses and resolves relative external_schemas path", func(t *testing.T) {
		t.Parallel()

		directory := t.TempDir()
		configPath := filepath.Join(directory, "sgl.yaml")
		require.NoError(t, os.WriteFile(configPath, []byte(`version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external
`), 0o600))

		loaded, err := Load(configPath)
		require.NoError(t, err)
		require.Len(t, loaded.Databases, 1)
		assert.Equal(t, filepath.Join(directory, "db", "external"), loaded.Databases[0].ExternalSchemas)
	})

	t.Run("rejects external_schemas matching migrations directory", func(t *testing.T) {
		t.Parallel()

		_, err := Parse([]byte(`version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    external_schemas: db/migrations
`), false)
		require.ErrorIs(t, err, ErrInvalid)
		assert.Contains(t, err.Error(), "external_schemas")
	})

	t.Run("rejects external_schemas overlapping another source path", func(t *testing.T) {
		t.Parallel()

		testCases := []struct {
			name     string
			settings string
			want     string
		}{
			{name: "inside migrations", settings: "    migrations: db/migrations\n    external_schemas: db/migrations/0000_ext.up.sql\n", want: "is inside migrations"},
			{name: "containing migrations", settings: "    migrations: db/sql/migrations\n    external_schemas: db/sql\n", want: "contains migrations"},
			{name: "same as queries", settings: "    queries: db/queries\n    external_schemas: db/queries\n", want: "is the same path as queries"},
			{name: "inside queries", settings: "    queries: db/queries\n    external_schemas: db/queries/ext.sql\n", want: "is inside queries"},
			{name: "same as schema_path", settings: "    schema_path: db/schema.sql\n    external_schemas: db/schema.sql\n", want: "is the same path as schema_path"},
		}
		for _, testCase := range testCases {
			t.Run(testCase.name, func(t *testing.T) {
				t.Parallel()

				_, err := Parse([]byte("version: 1\ndatabases:\n  - name: app\n    dialect: postgres\n"+testCase.settings), false)
				require.ErrorIs(t, err, ErrInvalid)
				assert.Contains(t, err.Error(), testCase.want)
			})
		}
	})

	t.Run("accepts external_schemas beside the other source paths", func(t *testing.T) {
		t.Parallel()

		_, err := Parse([]byte(`version: 1
databases:
  - name: app
    dialect: postgres
    migrations: db/migrations
    queries: db/queries
    external_schemas: db/external
`), false)
		require.NoError(t, err)
	})

	t.Run("JSON schema includes external_schemas", func(t *testing.T) {
		t.Parallel()

		var schema map[string]any
		require.NoError(t, json.Unmarshal(JSONSchema(), &schema))
		databases := objectAt(t, objectAt(t, objectAt(t, objectAt(t, schema, "properties"), "databases"), "items"), "properties")
		assert.Equal(t, "string", objectAt(t, databases, "external_schemas")["type"])
	})
}
