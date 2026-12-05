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
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/clickhouse"
	"seagull.sh/seagull/internal/dialect/cockroachdb"
	"seagull.sh/seagull/internal/dialect/duckdb"
	"seagull.sh/seagull/internal/dialect/mariadb"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestForeignKeysFollowTheTablesAndColumnsTheyReference(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		migrations  []string
		wantTable   string
		wantColumns []string
	}{
		{
			name: "a referenced table renamed",
			migrations: []string{
				"CREATE TABLE owners (id int PRIMARY KEY);",
				"CREATE TABLE pets (id int PRIMARY KEY, owner int, CONSTRAINT pets_owner FOREIGN KEY (owner) REFERENCES owners (id));",
				"ALTER TABLE owners RENAME TO keepers;",
			},
			wantTable: "keepers", wantColumns: []string{"id"},
		},
		{
			name: "a referenced table moved to another schema",
			migrations: []string{
				"CREATE SCHEMA archive;",
				"CREATE TABLE owners (id int PRIMARY KEY);",
				"CREATE TABLE pets (id int PRIMARY KEY, owner int, CONSTRAINT pets_owner FOREIGN KEY (owner) REFERENCES owners (id));",
				"ALTER TABLE owners SET SCHEMA archive;",
			},
			wantTable: "archive.owners", wantColumns: []string{"id"},
		},
		{
			name: "a referenced column renamed",
			migrations: []string{
				"CREATE TABLE owners (code int PRIMARY KEY);",
				"CREATE TABLE pets (id int PRIMARY KEY, owner int, CONSTRAINT pets_owner FOREIGN KEY (owner) REFERENCES public.owners (code));",
				"ALTER TABLE owners RENAME COLUMN code TO id;",
			},
			wantTable: "public.owners", wantColumns: []string{"id"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			catalogue, diagnostics := replayPostgresMigrations(t, testCase.migrations...)
			require.Empty(t, diagnosticMessages(diagnostics))
			pets := catalogue.LookupTable("", "pets")
			require.NotNil(t, pets)
			require.Equal(t, []string{"pets_pkey", "pets_owner"}, constraintNamesOf(pets.Constraints))
			require.Equal(t, sqlmodel.ConstraintForeignKey, pets.Constraints[1].Kind)
			require.Equal(t, testCase.wantTable, pets.Constraints[1].ForeignTable)
			require.Equal(t, testCase.wantColumns, pets.Constraints[1].ForeignColumns)
		})
	}
}

func TestDroppingAPrimaryKeyConstraintDropsTheKey(t *testing.T) {
	t.Parallel()

	catalogue, diagnostics := replayPostgresMigrations(t,
		"CREATE TABLE pets (id int NOT NULL, CONSTRAINT pets_key PRIMARY KEY (id));",
		"ALTER TABLE pets DROP CONSTRAINT pets_key;",
		"CREATE TABLE owners (id int NOT NULL);",
		"ALTER TABLE owners ADD CONSTRAINT owners_key PRIMARY KEY (id);",
		"ALTER TABLE owners RENAME COLUMN id TO code;",
	)
	require.Empty(t, diagnosticMessages(diagnostics))
	pets := catalogue.LookupTable("", "pets")
	require.Empty(t, pets.PrimaryKey)
	require.Empty(t, pets.Constraints)
	owners := catalogue.LookupTable("", "owners")
	require.Equal(t, []string{"code"}, owners.PrimaryKey)
	require.Equal(t, []string{"code"}, owners.Constraints[0].Columns)
}

func TestAConstraintOrIndexNameTheTableHoldsIsRefusedAsTheEngineRefusesIt(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine    dialect.DialectPort
		name      string
		migration string
		want      []string
	}{
		{
			name:   "PostgreSQL keeps one namespace for the constraints of a table, NOT NULL among them",
			engine: postgres.New(),
			migration: "CREATE TABLE t (a int, b int, CONSTRAINT k UNIQUE (a), CONSTRAINT k CHECK (b > 0));\n" +
				"CREATE TABLE u (a int CONSTRAINT n NOT NULL, b int CONSTRAINT n NOT NULL);\n" +
				"CREATE TABLE v (a int, b int, CONSTRAINT c CHECK (a > 0));\nALTER TABLE v ADD CONSTRAINT c CHECK (b > 0);\n" +
				"CREATE TABLE w (a int, CONSTRAINT c CHECK (a > 0));",
			want: []string{"constraint k already exists in table t", "constraint n already exists in table u", "constraint c already exists in table v"},
		},
		{
			name:      "CockroachDB keeps the names of NOT NULL constraints apart",
			engine:    cockroachdb.New(),
			migration: "CREATE TABLE t (a INT CONSTRAINT n NOT NULL, b INT CONSTRAINT n NOT NULL, CONSTRAINT k UNIQUE (a), CONSTRAINT k UNIQUE (b));",
			want:      []string{"constraint k already exists in table t"},
		},
		{
			name:   "PostgreSQL gives an index a name no other relation of the schema holds",
			engine: postgres.New(),
			migration: "CREATE TABLE t (a int);\nCREATE TABLE u (a int);\nCREATE INDEX i ON t (a);\nCREATE INDEX i ON u (a);\n" +
				"CREATE INDEX t ON u (a);\nCREATE INDEX IF NOT EXISTS i ON u (a);",
			want: []string{"relation public.i already exists", "relation public.t already exists"},
		},
		{
			name:      "CockroachDB gives an index a name no other index of the table holds",
			engine:    cockroachdb.New(),
			migration: "CREATE TABLE t (a INT);\nCREATE TABLE u (a INT);\nCREATE INDEX i ON t (a);\nCREATE INDEX i ON u (a);\nCREATE INDEX i ON t (a);",
			want:      []string{"index i already exists in table t"},
		},
		{
			name:      "DuckDB gives an index a name no other index of the schema holds",
			engine:    duckdb.New(),
			migration: "CREATE TABLE t (a INTEGER);\nCREATE TABLE u (a INTEGER);\nCREATE INDEX i ON t (a);\nCREATE INDEX i ON u (a);\nCREATE INDEX t ON u (a);",
			want:      []string{"index i already exists in schema main"},
		},
		{
			name:   "SQLite refuses an added check under any name a clause of the table gives, until its column is dropped",
			engine: sqlite.New(),
			migration: "CREATE TABLE t (a INTEGER, b INTEGER CONSTRAINT c DEFAULT 0, CONSTRAINT k CHECK (a > 0), CONSTRAINT k CHECK (a < 9));\n" +
				"ALTER TABLE t ADD CONSTRAINT c CHECK (a > 1);\nALTER TABLE t ADD CONSTRAINT k CHECK (a > 1);\n" +
				"ALTER TABLE t DROP COLUMN b;\nALTER TABLE t ADD CONSTRAINT c CHECK (a > 1);\n" +
				"CREATE INDEX i ON t (a);\nCREATE INDEX i ON t (a);",
			want: []string{"constraint c already exists in table t", "constraint k already exists in table t", "index i already exists in schema main"},
		},
		{
			name:   "ClickHouse refuses an added constraint under the name of another unless it says IF NOT EXISTS",
			engine: clickhouse.New(),
			migration: "CREATE TABLE t (a Int64, CONSTRAINT c CHECK a > 0, CONSTRAINT c CHECK a < 9) ENGINE = MergeTree ORDER BY a;\n" +
				"ALTER TABLE t ADD CONSTRAINT c CHECK a > 1;\nALTER TABLE t ADD CONSTRAINT IF NOT EXISTS c CHECK a > 1;",
			want: []string{"constraint c already exists in table t"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(testCase.engine, namespace.Default())
			diagnostics := applyMigration(t, builder, "migration.sql", testCase.migration, 0)

			require.Equal(t, testCase.want, diagnosticMessages(diagnostics))
		})
	}
}

func TestDroppingAColumnAKeyHoldsIsRefusedWhereTheEngineRefusesIt(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine    dialect.DialectPort
		name      string
		migration string
		want      []string
	}{
		{
			name:   "SQLite refuses to drop a primary key column or a column of a unique constraint",
			engine: sqlite.New(),
			migration: "CREATE TABLE t (id INTEGER PRIMARY KEY, a INTEGER, b INTEGER, c INTEGER, UNIQUE (a, b));\n" +
				"ALTER TABLE t DROP COLUMN id;\nALTER TABLE t DROP COLUMN b;\nALTER TABLE t DROP COLUMN c;",
			want: []string{
				"cannot drop column id while the primary key or a unique constraint of table t holds it",
				"cannot drop column b while the primary key or a unique constraint of table t holds it",
			},
		},
		{
			name:   "DuckDB refuses to drop a primary key column or a column of a unique constraint",
			engine: duckdb.New(),
			migration: "CREATE TABLE t (id INTEGER PRIMARY KEY, a INTEGER, b INTEGER, c INTEGER, CONSTRAINT k UNIQUE (b));\n" +
				"ALTER TABLE t DROP COLUMN id;\nALTER TABLE t DROP COLUMN b;\nALTER TABLE t DROP COLUMN c;",
			want: []string{
				"cannot drop column id while the primary key or a unique constraint of table t holds it",
				"cannot drop column b while the primary key or a unique constraint of table t holds it",
			},
		},
		{
			name:   "SQLite refuses to drop a column its own UNIQUE clause makes unique, named or not",
			engine: sqlite.New(),
			migration: "CREATE TABLE t (a INTEGER UNIQUE, b INTEGER CONSTRAINT k UNIQUE, c INTEGER);\n" +
				"ALTER TABLE t DROP COLUMN a;\nALTER TABLE t DROP COLUMN b;\nALTER TABLE t DROP COLUMN c;",
			want: []string{
				"cannot drop column a while the primary key or a unique constraint of table t holds it",
				"cannot drop column b while the primary key or a unique constraint of table t holds it",
			},
		},
		{
			name:      "PostgreSQL drops a primary key column with its key",
			engine:    postgres.New(),
			migration: "CREATE TABLE t (id integer PRIMARY KEY, a integer UNIQUE);\nALTER TABLE t DROP COLUMN id;\nALTER TABLE t DROP COLUMN a;",
			want:      []string{},
		},
		{
			name:      "CockroachDB refuses to drop a primary key column but drops a unique one",
			engine:    cockroachdb.New(),
			migration: "CREATE TABLE t (id INT PRIMARY KEY, a INT UNIQUE, b INT);\nALTER TABLE t DROP COLUMN id;\nALTER TABLE t DROP COLUMN a;",
			want:      []string{"cannot drop column id while the primary key of table t holds it"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(testCase.engine, namespace.Default())
			diagnostics := applyMigration(t, builder, "migration.sql", testCase.migration, 0)

			require.Equal(t, testCase.want, diagnosticMessages(diagnostics))
		})
	}
}

func TestDroppingAColumnDropsTheConstraintsInvolvingItOnPostgreSQL(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine dialect.DialectPort
		name   string
		want   []string
	}{
		{name: "PostgreSQL", engine: postgres.New(), want: []string{"bc"}},
		{name: "CockroachDB", engine: cockroachdb.New(), want: []string{"t_pkey", "bc"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			catalogue := replayMigrationsWith(t, testCase.engine,
				"CREATE TABLE p (x int, y int, PRIMARY KEY (x, y));",
				"CREATE TABLE t (a int, b int, c int, CONSTRAINT ab CHECK (a > b), CONSTRAINT aa CHECK (a > 0), CONSTRAINT bc CHECK (b > c), "+
					"CONSTRAINT abu UNIQUE (a, b), CONSTRAINT af FOREIGN KEY (a, b) REFERENCES p (x, y));",
				"CREATE INDEX ac ON t (a, c);",
				"ALTER TABLE t DROP COLUMN a;",
			)
			table := catalogue.LookupTable("", "t")
			require.NotNil(t, table)
			require.Equal(t, testCase.want, constraintNamesOf(table.Constraints))
			require.Empty(t, table.Indexes)
		})
	}
}

func TestDroppingAColumnAClauseOfTheTableReadsIsRefusedOnSQLite(t *testing.T) {
	t.Parallel()

	builder := newCatalogueBuilder(sqlite.New(), namespace.Default())
	diagnostics := applyMigration(t, builder, "migration.sql", strings.Join([]string{
		"CREATE TABLE p (id INTEGER PRIMARY KEY);",
		"CREATE TABLE f (a INTEGER, b INTEGER, FOREIGN KEY (a) REFERENCES p (id));",
		"ALTER TABLE f DROP COLUMN a;",
		"ALTER TABLE f DROP COLUMN b;",
		"CREATE TABLE r (a INTEGER REFERENCES p (id), b INTEGER CHECK (b > 0), c INTEGER);",
		"ALTER TABLE r DROP COLUMN a;",
		"ALTER TABLE r DROP COLUMN b;",
		"CREATE TABLE c (a INTEGER, b INTEGER CHECK (a > 0), d INTEGER, CONSTRAINT k CHECK (d > a));",
		"ALTER TABLE c DROP COLUMN a;",
		"ALTER TABLE c DROP COLUMN b;",
		"ALTER TABLE c DROP COLUMN d;",
		"ALTER TABLE c DROP CONSTRAINT k;",
		"ALTER TABLE c RENAME COLUMN d TO e;",
		"ALTER TABLE c DROP COLUMN e;",
		"CREATE TABLE g (a INTEGER, b INTEGER, x INTEGER GENERATED ALWAYS AS (a + 1));",
		"ALTER TABLE g DROP COLUMN a;",
		"ALTER TABLE g DROP COLUMN x;",
		"ALTER TABLE g DROP COLUMN a;",
		"CREATE TABLE added (a INTEGER, b INTEGER);",
		"ALTER TABLE added ADD CONSTRAINT ab CHECK (a > b);",
		"ALTER TABLE added DROP COLUMN b;",
		"ALTER TABLE added ADD COLUMN c INTEGER UNIQUE;",
		"ALTER TABLE added ADD COLUMN d INTEGER PRIMARY KEY;",
	}, "\n"), 0)

	require.Equal(t, []string{
		"cannot drop column a while a check, foreign key, generated column or index of table f reads it",
		"cannot drop column a while a check, foreign key, generated column or index of table c reads it",
		"cannot drop column d while a check, foreign key, generated column or index of table c reads it",
		"cannot drop column a while a check, foreign key, generated column or index of table g reads it",
		"cannot drop column b while a check, foreign key, generated column or index of table added reads it",
		"failed to interpret DDL: SQLite cannot add the UNIQUE column c to an existing table",
		"failed to interpret DDL: SQLite cannot add the PRIMARY KEY column d to an existing table",
	}, diagnosticMessages(diagnostics))
}

func TestIndexNamesKeepToTheNamespaceTheEngineGivesThem(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine    dialect.DialectPort
		name      string
		migration string
		want      []string
	}{
		{
			name:   "SQLite keeps index names from table and view names even with IF NOT EXISTS",
			engine: sqlite.New(),
			migration: "CREATE TABLE r (a INTEGER);\nCREATE VIEW v AS SELECT 1 AS x;\nCREATE INDEX r ON r (a);\n" +
				"CREATE INDEX IF NOT EXISTS v ON r (a);\nCREATE INDEX i ON r (a);\nCREATE INDEX IF NOT EXISTS i ON r (a);\n" +
				"CREATE TABLE IF NOT EXISTS i (a INTEGER);\nCREATE VIEW i AS SELECT 1 AS x;\nALTER TABLE r RENAME TO i;\n" +
				"CREATE TABLE u (a INTEGER, CONSTRAINT k UNIQUE (a));\nCREATE INDEX k ON u (a);",
			want: []string{
				"there is already a table or view named r", "there is already a table or view named v",
				"there is already an index named i", "there is already an index named i", "relation main.i already exists",
			},
		},
		{
			name:   "PostgreSQL gives the index behind a key the namespace of the schema's relations",
			engine: postgres.New(),
			migration: "CREATE TABLE t (a int);\nCREATE TABLE u (a int, b int);\nCREATE INDEX k ON t (a);\n" +
				"ALTER TABLE u ADD CONSTRAINT k UNIQUE (a);\nALTER TABLE u ADD CONSTRAINT k PRIMARY KEY (a);\nALTER TABLE u ADD CONSTRAINT k CHECK (a > 0);\n" +
				"CREATE TABLE v (a int, CONSTRAINT q UNIQUE (a));\nCREATE TABLE w (a int CONSTRAINT q UNIQUE);\n" +
				"CREATE INDEX q ON t (a);\nCREATE TABLE q (a int);\nCREATE TABLE IF NOT EXISTS q (a int);\n" +
				"CREATE TABLE y (a int, CONSTRAINT y UNIQUE (a));\nCREATE SEQUENCE s;\nCREATE TABLE z (a int, CONSTRAINT s PRIMARY KEY (a));\n" +
				"CREATE SCHEMA other;\nCREATE TABLE other.z (a int, CONSTRAINT q UNIQUE (a));\nALTER TABLE t RENAME TO q;",
			want: []string{
				"relation public.k already exists", "relation public.k already exists", "relation public.q already exists",
				"relation public.q already exists", "relation public.q already exists", "relation public.y already exists",
				"relation public.s already exists", "relation public.q already exists",
			},
		},
		{
			name:   "CockroachDB gives the index behind a key the namespace of its table's indexes",
			engine: cockroachdb.New(),
			migration: "CREATE TABLE t (a INT, b INT);\nCREATE TABLE u (a INT);\nCREATE INDEX k ON t (a);\n" +
				"ALTER TABLE u ADD CONSTRAINT k UNIQUE (a);\nALTER TABLE t ADD CONSTRAINT k UNIQUE (b);\nALTER TABLE t ADD CONSTRAINT k CHECK (b > 0);\n" +
				"CREATE TABLE v (a INT, CONSTRAINT q UNIQUE (a));\nCREATE INDEX q ON v (a);\nCREATE TABLE q (a INT);",
			want: []string{"index k already exists in table t", "index q already exists in table v"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(testCase.engine, namespace.Default())
			diagnostics := applyMigration(t, builder, "migration.sql", testCase.migration, 0)

			require.Equal(t, testCase.want, diagnosticMessages(diagnostics))
		})
	}
}

func TestMySQLKeyAndConstraintNamesFollowTheEngine(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine    dialect.DialectPort
		name      string
		migration string
		want      []string
	}{
		{
			name:   "MySQL 9.7 keeps one namespace for the checks of a database and one for its foreign keys",
			engine: mysql.New(),
			migration: "CREATE TABLE t (a INT, CONSTRAINT c1 CHECK (a > 0));\nCREATE TABLE u (a INT, CONSTRAINT c1 CHECK (a > 0));\n" +
				"CREATE TABLE u2 (a INT);\nALTER TABLE u2 ADD CONSTRAINT c1 CHECK (a > 0);\nCREATE TABLE p (id INT PRIMARY KEY);\n" +
				"CREATE TABLE f1 (a INT, CONSTRAINT fk1 FOREIGN KEY (a) REFERENCES p (id));\n" +
				"CREATE TABLE f2 (a INT, CONSTRAINT fk1 FOREIGN KEY (a) REFERENCES p (id));\n" +
				"CREATE TABLE f3 (a INT, CONSTRAINT c1 FOREIGN KEY (a) REFERENCES p (id), CONSTRAINT fk1 CHECK (a > 0));\n" +
				"CREATE TABLE g (a INT, CHECK (a > 0));\nCREATE TABLE h (a INT, CONSTRAINT g_chk_1 CHECK (a > 0));\n" +
				"CREATE TABLE n (a INT, CONSTRAINT zz CHECK (a > 0));\nALTER TABLE n DROP CHECK zz;\nCREATE TABLE n2 (a INT, CONSTRAINT zz CHECK (a > 0));\n" +
				"CREATE TABLE other.t (a INT, CONSTRAINT c1 CHECK (a > 0));",
			want: []string{
				"check constraint c1 already exists in table t", "check constraint c1 already exists in table t",
				"foreign key fk1 already exists in table f1", "check constraint g_chk_1 already exists in table g",
			},
		},
		{
			name:      "MySQL 8.4 keeps them so too",
			engine:    mysql.New(mysql.Options.WithServerVersion("8.4")),
			migration: "CREATE TABLE t (a INT, CONSTRAINT c1 CHECK (a > 0));\nCREATE TABLE u (a INT, CONSTRAINT c1 CHECK (a > 0));",
			want:      []string{"check constraint c1 already exists in table t"},
		},
		{
			name:      "MariaDB keeps the names of checks and foreign keys in their tables",
			engine:    mariadb.New(),
			migration: "CREATE TABLE t (a INT, CONSTRAINT c1 CHECK (a > 0));\nCREATE TABLE u (a INT, CONSTRAINT c1 CHECK (a > 0));",
			want:      []string{},
		},
		{
			name:   "MariaDB drops a check with DROP CONSTRAINT and has no DROP CHECK",
			engine: mariadb.New(),
			migration: "CREATE TABLE t (a INT, CONSTRAINT c1 CHECK (a > 0), CONSTRAINT c2 CHECK (a < 9));\n" +
				"ALTER TABLE t DROP CHECK c1;\nALTER TABLE t DROP CONSTRAINT c2;",
			want: []string{
				"failed to interpret DDL: syntax error near \"CHECK\": MariaDB drops a check with DROP CONSTRAINT and has no DROP CHECK",
			},
		},
		{
			name:      "MySQL drops a check with DROP CHECK",
			engine:    mysql.New(),
			migration: "CREATE TABLE t (a INT, CONSTRAINT c1 CHECK (a > 0));\nALTER TABLE t DROP CHECK c1;",
			want:      []string{},
		},
		{
			name:   "MySQL refuses PRIMARY as the name of any index but the primary key",
			engine: mysql.New(),
			migration: "CREATE TABLE p (id INT PRIMARY KEY);\nCREATE TABLE t1 (a INT, UNIQUE KEY `PRIMARY` (a));\n" +
				"CREATE TABLE t2 (a INT, CONSTRAINT `primary` UNIQUE (a));\nCREATE TABLE t3 (a INT, CONSTRAINT `PRIMARY` PRIMARY KEY (a));\n" +
				"CREATE TABLE t4 (a INT, CONSTRAINT `PRIMARY` FOREIGN KEY (a) REFERENCES p (id));\nCREATE INDEX `PRIMARY` ON t3 (a);\n" +
				"ALTER TABLE t3 ADD CONSTRAINT `PRIMARY` CHECK (a > 0);",
			want: []string{
				"incorrect index name PRIMARY, which only the primary key takes",
				"incorrect index name primary, which only the primary key takes",
				"incorrect index name PRIMARY, which only the primary key takes",
				"incorrect index name PRIMARY, which only the primary key takes",
			},
		},
		{
			name:      "MariaDB refuses PRIMARY so too",
			engine:    mariadb.New(),
			migration: "CREATE TABLE t1 (a INT, UNIQUE KEY `PRIMARY` (a));\n",
			want:      []string{"incorrect index name PRIMARY, which only the primary key takes"},
		},
		{
			name:   "MySQL refuses a foreign key whose index would take a key's name",
			engine: mysql.New(),
			migration: "CREATE TABLE p (id INT PRIMARY KEY);\n" +
				"CREATE TABLE q2 (a INT, b INT, UNIQUE KEY k2 (b), CONSTRAINT k2 FOREIGN KEY (a) REFERENCES p (id));\n" +
				"CREATE TABLE q3 (a INT, b INT, KEY k3 (a), CONSTRAINT k3 FOREIGN KEY (a) REFERENCES p (id));\n" +
				"CREATE TABLE q4 (a INT, b INT, KEY k4 (b));\nALTER TABLE q4 ADD CONSTRAINT k4 FOREIGN KEY (a) REFERENCES p (id);\n" +
				"CREATE TABLE q7 (a INT, b INT, KEY i7 (a));\nALTER TABLE q7 ADD CONSTRAINT k7 FOREIGN KEY (a) REFERENCES p (id);\nCREATE INDEX k7 ON q7 (b);\n" +
				"CREATE TABLE q11 (a INT, b INT, CONSTRAINT k11 FOREIGN KEY (a) REFERENCES p (id), CONSTRAINT k11 UNIQUE (b));",
			want: []string{
				"key name k2 is already used in table q2", "key name k4 is already used in table q4", "key name k11 is already used in table q11",
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(testCase.engine, namespace.Default())
			diagnostics := applyMigration(t, builder, "migration.sql", testCase.migration, 0)

			require.Equal(t, testCase.want, diagnosticMessages(diagnostics))
		})
	}
}

func TestClickHousePartsKeepTheirNamesApart(t *testing.T) {
	t.Parallel()

	builder := newCatalogueBuilder(clickhouse.New(), namespace.Default())
	diagnostics := applyMigration(t, builder, "migration.sql", strings.Join([]string{
		"CREATE TABLE t (a Int64, b Int64, INDEX i1 a TYPE minmax, PROJECTION p1 (SELECT a ORDER BY b), CONSTRAINT c1 ASSUME a > 0) " +
			"ENGINE = MergeTree ORDER BY a;",
		"ALTER TABLE t ADD INDEX i1 b TYPE minmax;",
		"ALTER TABLE t ADD INDEX IF NOT EXISTS i1 b TYPE minmax;",
		"CREATE INDEX i1 ON t (b) TYPE minmax;",
		"ALTER TABLE t ADD PROJECTION p1 (SELECT b ORDER BY a);",
		"ALTER TABLE t ADD PROJECTION IF NOT EXISTS p1 (SELECT b ORDER BY a);",
		"ALTER TABLE t ADD INDEX p1 a TYPE minmax;",
		"ALTER TABLE t ADD CONSTRAINT c1 CHECK b > 0;",
		"ALTER TABLE t ADD CONSTRAINT c1 ASSUME b > 0;",
		"ALTER TABLE t DROP CONSTRAINT c1;",
		"ALTER TABLE t ADD CONSTRAINT c1 CHECK b > 0;",
		"DROP INDEX i1 ON t;",
		"DROP INDEX i1 ON t;",
		"DROP INDEX IF EXISTS i1 ON t;",
		"CREATE INDEX i1 ON t b TYPE minmax;",
		"ALTER TABLE t DROP PROJECTION p1;",
		"ALTER TABLE t DROP PROJECTION p1;",
		"ALTER TABLE t ADD PROJECTION p1 (SELECT b ORDER BY a);",
		"CREATE TABLE u (a Int64, INDEX x a TYPE minmax, INDEX x a TYPE set(10)) ENGINE = MergeTree ORDER BY a;",
		"CREATE TABLE w (a Int64, PROJECTION x (SELECT a ORDER BY a), PROJECTION x (SELECT a ORDER BY a)) ENGINE = MergeTree ORDER BY a;",
		"CREATE TABLE v (a Int64, CONSTRAINT x ASSUME a > 0, CONSTRAINT x CHECK a > 1) ENGINE = MergeTree ORDER BY a;",
	}, "\n"), 0)

	require.Equal(t, []string{
		"index i1 already exists in table t",
		"index i1 already exists in table t",
		"projection p1 already exists in table t",
		"constraint c1 already exists in table t",
		"constraint c1 already exists in table t",
		"index i1 not found in table t",
		"projection p1 not found in table t",
		"index x already exists in table u",
		"projection x already exists in table w",
	}, diagnosticMessages(diagnostics))
}

func TestClickHouseReportsTheFirstPartBlockingAColumnChange(t *testing.T) {
	t.Parallel()

	builder := newCatalogueBuilder(clickhouse.New(), namespace.Default())
	diagnostics := applyMigration(t, builder, "migration.sql", `CREATE TABLE events (
		id Int64, score Int64,
		PROJECTION z_projection (SELECT score ORDER BY id), PROJECTION a_projection (SELECT score ORDER BY id),
		INDEX z_index score TYPE minmax, INDEX a_index score TYPE minmax
	) ENGINE = MergeTree ORDER BY id;
	ALTER TABLE events DROP COLUMN score;
	ALTER TABLE events RENAME COLUMN score TO points;`, 0)
	require.Equal(t, []string{
		"cannot drop column score of table events because index a_index reads it",
		"cannot rename column score of table events because projection a_projection reads it",
	}, diagnosticMessages(diagnostics))
}
