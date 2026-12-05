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

package harness

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunnerSchemaReferencesSeparateFixtureSetupAndRuntimeDDL(t *testing.T) {
	testCases := []struct {
		name        string
		runner      string
		want        []string
		usesFixture bool
	}{
		{
			name:        "calls and constants",
			usesFixture: false,
			runner: "package main\n\nconst schema = `CREATE TABLE a (id INTEGER);\nCREATE VIEW v AS SELECT id FROM a;`\n\n" +
				"func main() {\n\trun(schema)\n\trun(`INSERT INTO a VALUES (1)`)\n\trun(\"  alter table a add column b TEXT\")\n" +
				"\trun(`SELECT 1`)\n\trun(`DROP VIEW v`)\n}\n",
			want: []string{
				"CREATE TABLE a (id INTEGER);\nCREATE VIEW v AS SELECT id FROM a;",
				"  alter table a add column b TEXT",
				"DROP VIEW v",
			},
		},
		{
			name:        "migration helper with no inline schema",
			usesFixture: true,
			runner:      "package main\n\nfunc main() { applyCaseMigrations(ctx, conn); run(`SELECT 1`, \"CREATED\") }\n",
			want:        nil,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			directory := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(directory, runnerFile), []byte(testCase.runner), 0o600))

			usesFixture, ddl := runnerSchemaReferences(t, filepath.Join(directory, runnerFile))
			assert.Equal(t, testCase.usesFixture, usesFixture)
			assert.Equal(t, testCase.want, ddl)
		})
	}
}
