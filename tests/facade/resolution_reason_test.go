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

package facade_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_duckdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
)

func TestDiagnosticsExplainWhyANameCouldNotBeResolved(t *testing.T) {
	t.Parallel()

	shallowMySQL := dialect_engine_mysql.New(dialect_engine_mysql.WithMaxParseDepth(4))
	nestedOrders := "SELECT * FROM (SELECT * FROM (SELECT * FROM (SELECT * FROM (SELECT * FROM orders) a) b) c) d"

	for _, testCase := range []struct {
		name    string
		engine  dialect.Dialect
		schema  string
		query   string
		code    string
		subject string
		reason  string
	}{
		{name: "absent table", engine: dialect_engine_mysql.New(), query: "SELECT 1 FROM absent", code: "Q003", subject: "absent", reason: "unknown"},
		{name: "view with an unanalysed body", engine: shallowMySQL, schema: "CREATE VIEW v AS " + nestedOrders + ";",
			query: "SELECT v.id FROM v", code: "Q001", subject: "id", reason: "not_modelled"},
		{name: "table with an unanalysed body", engine: shallowMySQL, schema: "CREATE TABLE t AS " + nestedOrders + ";",
			query: "SELECT id FROM t", code: "Q001", subject: "id", reason: "not_modelled"},
		{name: "table copied from an unanalysed body", engine: shallowMySQL, schema: "CREATE TABLE t AS " + nestedOrders + "; CREATE TABLE copied LIKE t;",
			query: "SELECT id FROM copied", code: "Q001", subject: "id", reason: "not_modelled"},
		{name: "star from an unanalysed table in a view", engine: shallowMySQL, schema: "CREATE TABLE t AS " + nestedOrders + "; CREATE VIEW v AS SELECT * FROM t;",
			query: "SELECT v.id FROM v", code: "Q001", subject: "id", reason: "not_modelled"},
		{name: "star from an unanalysed view in a table", engine: shallowMySQL, schema: "CREATE VIEW v AS " + nestedOrders + "; CREATE TABLE t AS SELECT * FROM v;",
			query: "SELECT t.id FROM t", code: "Q001", subject: "id", reason: "not_modelled"},
		{name: "stored view over a runtime star", engine: dialect_engine_duckdb.New(), schema: "CREATE VIEW v AS SELECT * FROM read_parquet('f');",
			query: "SELECT v.weight FROM v", code: "Q001", subject: "weight", reason: "opaque"},
		{name: "stored view over a known projection", engine: dialect_engine_mysql.New(), schema: "CREATE TABLE t AS TABLE orders; CREATE VIEW v AS SELECT 1 AS id FROM t;",
			query: "SELECT v.extra FROM v", code: "Q001", subject: "extra", reason: "unknown"},
		{name: "file columns", engine: dialect_engine_duckdb.New(), query: "SELECT weight FROM read_parquet('catches.parquet') c",
			code: "Q001", subject: "weight", reason: "opaque"},
		{name: "star through a derived table", engine: dialect_engine_duckdb.New(), query: "SELECT weight FROM (SELECT * FROM read_parquet('f')) AS t",
			code: "Q001", subject: "weight", reason: "opaque"},
		{name: "star through an aliased CTE", engine: dialect_engine_duckdb.New(), query: "WITH input AS (SELECT f.* FROM read_parquet('f') f) SELECT t.weight FROM input t",
			code: "Q001", subject: "weight", reason: "opaque"},
		{name: "explicit projection of file column", engine: dialect_engine_duckdb.New(), query: "SELECT t.extra FROM (SELECT 1 AS id FROM read_parquet('f')) t",
			code: "Q001", subject: "extra", reason: "unknown"},
		{name: "qualified file column", engine: dialect_engine_duckdb.New(), query: "SELECT c.weight FROM read_parquet('catches.parquet') c",
			code: "Q001", subject: "weight", reason: "opaque"},
		{name: "broken view", engine: dialect_engine_mysql.New(), schema: "CREATE VIEW v AS SELECT id FROM orders; DROP TABLE orders;",
			query: "SELECT 1 FROM v", code: "Q003", subject: "v", reason: "invalid"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			analyser, err := seagull.NewAnalyser(testCase.engine)
			require.NoError(t, err)
			project := fstest.MapFS{
				"db/migrations/001_schema.up.sql": {Data: []byte(ordersMigration + "\n" + testCase.schema)},
				"db/queries/subject.sql":          {Data: []byte("-- sgl.query(Subject, many)\n" + testCase.query + ";")},
			}
			report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: project, MigrationDir: "db/migrations", QueryDir: "db/queries"})
			require.NoError(t, err)
			for _, diagnostic := range report.Diagnostics {
				if diagnostic.Code == testCase.code && diagnostic.Subject != nil && diagnostic.Subject.Name == testCase.subject {
					require.Equal(t, testCase.reason, string(diagnostic.Subject.Reason))
					if testCase.reason != "unknown" {
						require.Empty(t, diagnostic.Suggestion)
					}
					return
				}
			}
			t.Fatalf("missing %s about %q in %v", testCase.code, testCase.subject, report.Diagnostics)
		})
	}
}
