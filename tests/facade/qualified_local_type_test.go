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
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_cockroachdb"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_postgres"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_timescaledb"
)

func TestQualifiedLocalTypesKeepTheirSchemaIdentity(t *testing.T) {
	t.Parallel()
	files := os.DirFS("testdata/qualified_local_types")
	for _, tc := range []struct {
		name           string
		engine         dialect.Dialect
		recordCategory dialect.SQLTypeCategory
		refusesRecords bool
	}{
		{"PostgreSQL 18.7", dialect_engine_postgres.New(dialect_engine_postgres.WithServerVersion("18.7")), dialect.TypeCategoryComposite, false},
		{"TimescaleDB on PostgreSQL 18.6", dialect_engine_timescaledb.New(dialect_engine_timescaledb.WithServerVersion("18.6")), dialect.TypeCategoryComposite, false},
		{"CockroachDB 26.4.0", dialect_engine_cockroachdb.New(dialect_engine_cockroachdb.WithServerVersion("26.4.0")), dialect.TypeCategoryUnknown, true},
		{"unclassified CockroachDB release", dialect_engine_cockroachdb.New(dialect_engine_cockroachdb.WithServerVersion("26.4.1")), dialect.TypeCategoryUnknown, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			analyser, err := seagull.NewAnalyser(tc.engine)
			require.NoError(t, err)
			report, err := analyser.Analyse(t.Context(), seagull.AnalysisInput{Migrations: files, MigrationDir: "migrations", Queries: files, QueryDir: "queries"})
			require.NoError(t, err)
			enums := report.Catalogue.LookupTable("app", "enums")
			require.NotNil(t, enums)
			require.GreaterOrEqual(t, len(enums.Columns), 4)
			for index := range 2 {
				c := enums.Columns[index]
				require.Equal(t, index, c.ArrayDimensions)
				require.Equal(t, "app", c.SQLType.Schema)
				require.Equal(t, "int4", c.SQLType.EngineName)
				require.Equal(t, dialect.TypeCategoryEnum, c.SQLType.Category)
				require.Equal(t, []string{"warm", "cold"}, c.SQLType.EnumValues)
			}
			n, s := enums.Columns[2].SQLType, enums.Columns[3].SQLType
			require.Equal(t, "pg_catalog", n.Schema)
			require.Equal(t, dialect.TypeCategoryInteger, n.Category)
			require.Equal(t, 32, n.Width)
			require.Equal(t, "pg_catalog", s.Schema)
			require.Equal(t, dialect.TypeCategoryText, s.Category)
			records := report.Catalogue.LookupTable("app", "records")
			if tc.refusesRecords {
				require.Nil(t, records)
				require.Len(t, report.Diagnostics, 1)
				require.Equal(t, "Q010", report.Diagnostics[0].Code)
				require.Contains(t, report.Diagnostics[0].Message, "cannot use table record type app.text")
				return
			}
			require.NoError(t, report.Err())
			require.NotNil(t, records)
			require.GreaterOrEqual(t, len(records.Columns), 2)
			for index, column := range records.Columns[:2] {
				require.Equal(t, index, column.ArrayDimensions)
				require.Equal(t, tc.recordCategory, column.SQLType.Category)
				require.Equal(t, "app", column.SQLType.Schema)
				require.Equal(t, "text", column.SQLType.EngineName)
			}
			require.Len(t, report.Queries, 1)
			outputs := report.Queries[0].OutputColumns
			require.Len(t, outputs, 4)
			require.Equal(t, dialect.TypeCategoryEnum, outputs[0].SQLType.Category)
			require.Equal(t, dialect.TypeCategoryArray, outputs[1].SQLType.Category)
			require.NotNil(t, outputs[1].SQLType.ElementType)
			require.Equal(t, outputs[0].SQLType.EnumValues, outputs[1].SQLType.ElementType.EnumValues)
		})
	}
}
