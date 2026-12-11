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

//go:build integration

package postgres_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

func TestPostgresInferredNumericTypesMatchTheServer(t *testing.T) {
	harness.CheckTypes(t, &harness.TypeSuite{
		Dialect:   func() dialect.Dialect { return dialect_engine_postgres.New() },
		Database:  openMigrationDatabase(t),
		Probe:     harness.ValueTypeProbe("pg_typeof(%s)::text"),
		Parse:     harness.PostgresTypeName,
		Allowlist: harness.TypeAllowlist{},
		Schema:    harness.PostgresNumericSchema(),
		Rows:      harness.PostgresNumericRows(),
		Queries:   harness.PostgresNumericProbes(),
		Width:     true,
	})
}

func TestPostgresInferredPlaceholderTypesMatchTheServer(t *testing.T) {
	harness.CheckParameterTypes(t, &harness.TypeSuite{
		Dialect:   func() dialect.Dialect { return dialect_engine_postgres.New() },
		Database:  openMigrationDatabase(t),
		Probe:     nil,
		Parse:     harness.PostgresTypeName,
		Allowlist: harness.TypeAllowlist{},
		Schema:    harness.PostgresNumericSchema(),
		Rows:      harness.PostgresNumericRows(),
		Queries:   harness.PostgresParameterProbes(),
		Width:     true,
	}, harness.PostgresPreparedTypes)
}

func TestPostgresUntypedConditionalBranchesMatchServerBehaviour(t *testing.T) {
	database := openMigrationDatabase(t)
	ctx := t.Context()
	connection, err := database.Conn(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })

	const schemaSQL = `CREATE TABLE cond_jobs (
		id BIGINT PRIMARY KEY,
		name TEXT NOT NULL,
		run_at TIMESTAMPTZ NOT NULL
	);`
	_, err = connection.ExecContext(ctx, schemaSQL)
	require.NoError(t, err)

	testCases := []struct {
		name           string
		sql            string
		wantServerFail bool
		wantQ063       bool
	}{
		{
			name:           "CASE with two bare timestamptz parameters fails on server and warns",
			sql:            "UPDATE cond_jobs SET run_at = CASE WHEN $1 THEN $2 ELSE $3 END WHERE id = $4",
			wantServerFail: true,
			wantQ063:       true,
		},
		{
			name:           "CASE with one cast branch succeeds on server without warning",
			sql:            "UPDATE cond_jobs SET run_at = CASE WHEN $1 THEN $2::timestamptz ELSE $3 END WHERE id = $4",
			wantServerFail: false,
			wantQ063:       false,
		},
		{
			name:           "CASE with typed column branch succeeds on server without warning",
			sql:            "UPDATE cond_jobs SET run_at = CASE WHEN $1 THEN $2 ELSE run_at END WHERE id = $3",
			wantServerFail: false,
			wantQ063:       false,
		},
		{
			name:           "CASE with two bare text parameters succeeds on server without warning",
			sql:            "UPDATE cond_jobs SET name = CASE WHEN $1 THEN $2 ELSE $3 END WHERE id = $4",
			wantServerFail: false,
			wantQ063:       false,
		},
		{
			name:           "COALESCE with two bare timestamptz parameters fails on server and warns",
			sql:            "UPDATE cond_jobs SET run_at = COALESCE($1, $2) WHERE id = $3",
			wantServerFail: true,
			wantQ063:       true,
		},
		{
			name:           "NULLIF with two bare timestamptz parameters fails on server and warns",
			sql:            "UPDATE cond_jobs SET run_at = NULLIF($1, $2) WHERE id = $3",
			wantServerFail: true,
			wantQ063:       true,
		},
		{
			name:           "GREATEST with two bare timestamptz parameters fails on server and warns",
			sql:            "UPDATE cond_jobs SET run_at = GREATEST($1, $2) WHERE id = $3",
			wantServerFail: true,
			wantQ063:       true,
		},
		{
			name:           "LEAST with two bare timestamptz parameters fails on server and warns",
			sql:            "UPDATE cond_jobs SET run_at = LEAST($1, $2) WHERE id = $3",
			wantServerFail: true,
			wantQ063:       true,
		},
		{
			name:           "COALESCE whose parameter a CTE types succeeds on server without warning",
			sql:            "WITH old AS (SELECT id FROM cond_jobs WHERE run_at < $1) UPDATE cond_jobs SET run_at = COALESCE($1, $2) WHERE id IN (SELECT id FROM old)",
			wantServerFail: false,
			wantQ063:       false,
		},
		{
			name:           "COALESCE whose parameter a subquery types succeeds on server without warning",
			sql:            "UPDATE cond_jobs SET run_at = COALESCE($1, $2) WHERE id IN (SELECT id FROM cond_jobs WHERE run_at < $1)",
			wantServerFail: false,
			wantQ063:       false,
		},
		{
			name:           "COALESCE of a parameter and a quoted literal fails on server and warns",
			sql:            "UPDATE cond_jobs SET run_at = COALESCE($1, 'epoch') WHERE id = $2",
			wantServerFail: true,
			wantQ063:       true,
		},
		{
			name:           "COALESCE in an INSERT's select list fails on server and warns",
			sql:            "INSERT INTO cond_jobs (id, name, run_at) SELECT $1, 'x', COALESCE($2, $3)",
			wantServerFail: true,
			wantQ063:       true,
		},
		{
			name:           "COALESCE compared with a timestamptz column fails on server and warns",
			sql:            "SELECT id FROM cond_jobs WHERE run_at = COALESCE($1, $2)",
			wantServerFail: true,
			wantQ063:       true,
		},
		{
			name:           "advisory lock with hashtextextended succeeds without diagnostics",
			sql:            "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))",
			wantServerFail: false,
			wantQ063:       false,
		},
	}

	for index, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, prepared := harness.PostgresPreparedTypes(t, connection, index, testCase.sql)
			require.Equal(t, !testCase.wantServerFail, prepared, "live PostgreSQL prepare result for %q", testCase.sql)

			analyser, err := seagull.NewAnalyser(dialect_engine_postgres.New())
			require.NoError(t, err)
			report, err := analyser.Analyse(ctx, seagull.AnalysisInput{
				Migrations: fstest.MapFS{"001_schema.up.sql": &fstest.MapFile{Data: []byte(schemaSQL)}},
				Queries:    fstest.MapFS{"jobs.sql": &fstest.MapFile{Data: []byte("-- sgl.query(name: Probe, command: exec)\n" + testCase.sql + ";\n")}},
			})
			require.NoError(t, err)

			hasQ063 := false
			for _, diagnostic := range report.Diagnostics {
				if diagnostic.Code == seagull.CodeEngineReading {
					hasQ063 = true
				}
			}
			require.Equal(t, testCase.wantQ063, hasQ063, "diagnostics: %+v", report.Diagnostics)
		})
	}
}
