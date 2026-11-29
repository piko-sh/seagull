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
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_clickhouse"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
)

func TestLiveFixturesBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("vets each live target's generated package")
	}
	for _, live := range []LiveBenchmark{
		{Name: "postgres", Family: LivePostgres, Dialect: func() dialect.Dialect { return dialect_engine_postgres.New() },
			Targets: []LiveTarget{LivePgx(), LiveDatabaseSQL("github.com/jackc/pgx/v5/stdlib", "pgx")}},
		{Name: "mysql", Family: LiveMySQL, Dialect: func() dialect.Dialect { return dialect_engine_mysql.New() },
			Targets: []LiveTarget{LiveDatabaseSQL("github.com/go-sql-driver/mysql", "mysql")}},
		{Name: "clickhouse", Family: LiveClickHouse, Dialect: func() dialect.Dialect { return dialect_engine_clickhouse.New() },
			Targets: []LiveTarget{LiveDatabaseSQL("github.com/ClickHouse/clickhouse-go/v2", "clickhouse"), LiveNative()}},
	} {
		for _, target := range live.Targets {
			name := live.Name + "_" + target.Name
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				names := writeLiveSources(t, &live, &target, t.TempDir(), name)
				arguments := append([]string{"vet"}, names...)
				command := testkit.GoCommand(t, "", []string{workspaceVariable + "=" + os.Getenv(workspaceVariable)}, arguments...)
				output, err := command.CombinedOutput()
				require.NoError(t, err, "go %s\n%s", strings.Join(arguments[:1], " "), output)
			})
		}
	}
}

func TestLiveTargetConstants(t *testing.T) {
	sqlTarget := LiveDatabaseSQL("github.com/go-sql-driver/mysql", "mysql")
	source := liveTargetConstants(&sqlTarget, "mysql_sql")
	require.Contains(t, source, `import _ "github.com/go-sql-driver/mysql"`)
	require.Contains(t, source, `const liveName = "mysql_sql"`)
	require.Contains(t, source, `const liveDriver = "mysql"`)
	pgxTarget := LivePgx()
	require.NotContains(t, liveTargetConstants(&pgxTarget, "postgres_pgx"), "import")
}
