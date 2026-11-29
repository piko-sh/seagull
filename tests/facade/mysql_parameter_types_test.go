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
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mariadb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mysql"
)

func TestPreparedNumericFunctionArguments(t *testing.T) {
	t.Parallel()
	const migration = `CREATE TABLE numbers (i4 INT NOT NULL, u8 BIGINT UNSIGNED NOT NULL, f4 FLOAT, n DECIMAL(12,3), t VARCHAR(23));
CREATE SCHEMA custom;
CREATE FUNCTION custom.mod(x VARCHAR(23), y VARCHAR(23)) RETURNS VARCHAR(23) DETERMINISTIC RETURN x;`
	cases := []struct {
		query string
		mysql string
		maria string
	}{
		{"SELECT ROUND(?) AS v FROM numbers", "decimal -> decimal", "float64 -> float64"},
		{"SELECT ROUND(?,?) AS v FROM numbers", "decimal,int64 -> decimal", "float64,int32 -> float64"},
		{"SELECT ROUND(u8,?) AS v FROM numbers", "int64 -> uint64", "int32 -> int64"},
		{"SELECT TRUNCATE(?,?) AS v FROM numbers", "decimal,int64 -> decimal", "float64,int32 -> float64"},
		{"SELECT TRUNCATE(f4,?) AS v FROM numbers", "int64 -> float64", "int32 -> float64"},
		{"SELECT MOD(?,i4) AS v FROM numbers", "int64 -> int64", "float64 -> float64"},
		{"SELECT MOD(i4,?) AS v FROM numbers", "int64 -> int64", "float64 -> float64"},
		{"SELECT MOD(?,u8) AS v FROM numbers", "uint64 -> uint64", "float64 -> float64"},
		{"SELECT MOD(u8,?) AS v FROM numbers", "uint64 -> uint64", "float64 -> float64"},
		{"SELECT MOD(?,n) AS v FROM numbers", "decimal -> decimal", "float64 -> decimal"},
		{"SELECT MOD(f4,?) AS v FROM numbers", "float64 -> float64", "float64 -> float64"},
		{"SELECT MOD(?,t) AS v FROM numbers", "text -> float64", "float64 -> float64"},
		{"SELECT MOD(?,NULL) AS v FROM numbers", "binary -> float64", "float64 -> float64"},
		{"SELECT MOD(NULL,?) AS v FROM numbers", "binary -> float64", "float64 -> float64"},
		{"SELECT MOD(?,?) AS v FROM numbers", "float64,float64 -> float64", "float64,float64 -> float64"},
		{"SELECT MOD(i4,u8) AS v FROM numbers", " -> int64", " -> uint64"},
		{"SELECT MOD(u8,i4) AS v FROM numbers", " -> uint64", " -> uint64"},
		{"SELECT ROUND(NULL) AS v FROM numbers", " -> float64", " -> float64"},
		{"SELECT MOD(NULL,i4) AS v FROM numbers", " -> float64", " -> float64"},
		{"SELECT ABS(?) AS v FROM numbers", "float64 -> float64", "float64 -> float64"},
		{"SELECT ROUND(ABS(?)) AS v FROM numbers", "decimal -> decimal", "float64 -> float64"},
		{"SELECT ROUND(i4,ABS(?)) AS v FROM numbers", "int64 -> int64", "float64 -> int64"},
		{"SELECT MOD(ROUND(?),i4) AS v FROM numbers", "decimal -> decimal", "float64 -> float64"},
		{"SELECT ROUND(MOD(?,u8),?) AS v FROM numbers", "uint64,int64 -> uint64", "float64,int32 -> float64"},
		{"SELECT MOD(?,CAST(? AS SIGNED)) AS v FROM numbers", "int64,int64 -> int64", "float64,int64 -> float64"},
		{"SELECT GREATEST(i4,?) AS v FROM numbers", "int64 -> int64", "int32 -> int32"},
		{"SELECT LEAST(i4,?) AS v FROM numbers", "int64 -> int64", "int32 -> int32"},
		{"SELECT GREATEST(u8,?) AS v FROM numbers", "uint64 -> uint64", "uint64 -> uint64"},
		{"SELECT LEAST(n,?) AS v FROM numbers", "decimal -> decimal", "decimal -> decimal"},
		{"SELECT GREATEST(f4,?) AS v FROM numbers", "float64 -> float64", "float32 -> float32"},
		{"SELECT LEAST(t,?) AS v FROM numbers", "text -> text", "text -> text"},
		{"SELECT GREATEST(?,?) AS v FROM numbers", "text,text -> text", "unknown,unknown -> unknown"},
		{"SELECT GREATEST(i4,NULL) AS v FROM numbers", " -> int32", " -> int32"},
		{"SELECT i4 AS v FROM numbers WHERE MOD(?,i4)>0", "int64 -> int32", "float64 -> int32"},
		{"UPDATE numbers SET f4=MOD(?,i4)", "int64 -> ", "float64 -> "},
		{"INSERT INTO numbers(i4) VALUES(ROUND(?))", "decimal -> ", "float64 -> "},
		{"SELECT custom.mod(?,t) AS v FROM numbers", "text -> text", "text -> text"},
		{"SELECT MOD(:v,i4) + ROUND(:v) AS v FROM numbers", "int64 -> decimal", "float64 -> float64"},
		{"SELECT ROUND(:v) + MOD(:v,i4) AS v FROM numbers", "decimal -> decimal", "float64 -> float64"},
		{"SELECT (SELECT ROUND(ABS(?))) AS v FROM numbers", "decimal -> decimal", "float64 -> float64"},
		{"SELECT ROUND(ABS(?)) AS v FROM numbers WHERE u8=?", "decimal,uint64 -> decimal", "float64,uint64 -> float64"},
		{"SELECT ROUND(MOD(?,?)) AS v FROM numbers", "decimal,decimal -> decimal", "float64,float64 -> float64"},
		{"SELECT MOD(ABS(?),?) AS v FROM numbers", "float64,float64 -> float64", "float64,float64 -> float64"},
		{"SELECT MOD(i4,ABS(?)) AS v FROM numbers", "int64 -> int64", "float64 -> float64"},
		{"SELECT ABS(ROUND(?)) AS v FROM numbers", "decimal -> decimal", "float64 -> float64"},
		{"SELECT CAST(ROUND(?) AS DOUBLE) AS v FROM numbers", "decimal -> float64", "float64 -> float64"},
		{"SELECT LEAST(?,u8) AS v FROM numbers", "uint64 -> uint64", "uint64 -> uint64"},
		{"SELECT GREATEST(n,?) AS v FROM numbers", "decimal -> decimal", "decimal -> decimal"},
		{"SELECT LEAST(f4,?) AS v FROM numbers", "float64 -> float64", "float32 -> float32"},
		{"SELECT LEAST(?,?) AS v FROM numbers", "text,text -> text", "unknown,unknown -> unknown"},
		{"SELECT LEAST(i4,NULL) AS v FROM numbers", " -> int32", " -> int32"},
	}
	for _, profile := range []struct {
		name   string
		engine dialect.Dialect
	}{
		{"mysql-8.4", dialect_engine_mysql.New(dialect_engine_mysql.WithServerVersion("8.4.13"))},
		{"mysql-9.7", dialect_engine_mysql.New(dialect_engine_mysql.WithServerVersion("9.7.4"))},
		{"mariadb", dialect_engine_mariadb.New(dialect_engine_mariadb.WithServerVersion("12.3.3"))},
	} {
		t.Run(profile.name, func(t *testing.T) {
			analyser, err := seagull.NewAnalyser(profile.engine)
			require.NoError(t, err)
			var sql strings.Builder
			for i, c := range cases {
				command := "one"
				if !strings.HasPrefix(c.query, "SELECT") {
					command = "exec"
				}
				fmt.Fprintf(&sql, "-- sgl.query(name: Probe%d, command: %s)\n%s;\n", i, command, c.query)
			}
			files := fstest.MapFS{
				"m/001_schema.up.sql": {Data: []byte(migration)},
				"q/probes.sql":        {Data: []byte(sql.String())},
			}
			report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "m", QueryDir: "q"})
			require.NoError(t, err)
			require.NoError(t, report.Err())
			require.Len(t, report.Queries, len(cases))
			for _, query := range report.Queries {
				var i int
				_, err := fmt.Sscanf(query.Name, "Probe%d", &i)
				require.NoError(t, err)
				c := cases[i]
				want := c.mysql
				if profile.name == "mariadb" {
					want = c.maria
				}
				var inputs, outputs []string
				for _, parameter := range query.Parameters {
					inputs = append(inputs, preparedSQLDomain(parameter.SQLType))
				}
				for _, column := range query.OutputColumns {
					outputs = append(outputs, preparedSQLDomain(column.SQLType))
				}
				got := strings.Join(inputs, ",") + " -> " + strings.Join(outputs, ",")
				assert.Equal(t, want, got, c.query)
			}
		})
	}
}

func TestDeclaredInputPrecedesThePreparedNumericDomain(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"m/001_schema.up.sql": {Data: []byte("CREATE TABLE items(id INT);")},
		"q/hint.sql": {Data: []byte(`-- sgl.query(Hint, one)
-- ?1 as sgl.param(choice, type: varchar)
SELECT ROUND(?) AS value;`)},
	}
	analyser, err := seagull.NewAnalyser(dialect_engine_mysql.New())
	require.NoError(t, err)
	report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "m", Queries: files, QueryDir: "q"})
	require.NoError(t, err)
	require.NoError(t, report.Err())
	require.Len(t, report.Queries, 1)
	query := report.Queries[0]
	require.Len(t, query.Parameters, 1)
	require.Equal(t, "choice", query.Parameters[0].Name)
	require.Equal(t, "text", preparedSQLDomain(query.Parameters[0].SQLType))
	require.Equal(t, "decimal", preparedSQLDomain(query.OutputColumns[0].SQLType))
}

func preparedSQLDomain(typ dialect.SQLType) string {
	switch typ.Category {
	case dialect.TypeCategoryInteger:
		if typ.Unsigned {
			return fmt.Sprintf("uint%d", typ.Width)
		}
		return fmt.Sprintf("int%d", typ.Width)
	case dialect.TypeCategoryFloat:
		return fmt.Sprintf("float%d", typ.Width)
	default:
		return typ.Category.String()
	}
}
