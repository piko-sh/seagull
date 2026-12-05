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
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_clickhouse"
	"seagull.sh/seagull/sdk/emit"
)

func TestFuzzResultTypeNamePreservesUnsafeMismatches(t *testing.T) {
	engines := []string{engineprofile.Postgres, engineprofile.SQLite, engineprofile.MySQL, engineprofile.MariaDB, engineprofile.DuckDB, engineprofile.ClickHouse, engineprofile.CockroachDB, engineprofile.TimescaleDB}
	for _, engine := range engines {
		for _, parameters := range []bool{false, true} {
			for _, inferred := range []dialect.SQLTypeCategory{dialect.TypeCategoryInteger, dialect.TypeCategoryDecimal, dialect.TypeCategoryFloat} {
				for _, observed := range []string{"BIGINT", "DECIMAL", "DOUBLE", "TEXT"} {
					suite := FuzzSuite{Engine: engine, ParseType: MySQLTypeName}
					want := observed
					if engine == engineprofile.MariaDB && parameters && inferred == dialect.TypeCategoryDecimal && observed == "BIGINT" {
						want = "DECIMAL"
					}
					got := fuzzResultTypeName(suite, dialect.SQLType{Category: inferred}, parameters, observed)
					require.Equal(t, want, got, "%s parameters %v inferred %v observed %s", engine, parameters, inferred, observed)
				}
			}
		}
	}
	problems := compareTypes(inferredType{sqlType: dialect.SQLType{Category: dialect.TypeCategoryInteger}}, "DECIMAL", ReportedType{Category: dialect.TypeCategoryDecimal}, false)
	require.NotEmpty(t, problems, "integer inference accepted a decimal result")
}

func TestNumericTypeAdaptersPreserveSignedness(t *testing.T) {
	for _, current := range []struct {
		name     string
		parse    func(string) (ReportedType, bool)
		signed   string
		unsigned string
	}{
		{name: engineprofile.MySQL, parse: MySQLTypeName, signed: "BIGINT", unsigned: "UNSIGNED BIGINT"},
		{name: engineprofile.DuckDB, parse: DuckDBTypeName, signed: "BIGINT", unsigned: "UBIGINT"},
		{name: engineprofile.ClickHouse, parse: ClickHouseTypeName, signed: "Int64", unsigned: "UInt64"},
	} {
		t.Run(current.name, func(t *testing.T) {
			first, ok := current.parse(current.unsigned)
			require.True(t, ok, "unsigned metadata was not recognised")
			require.Equal(t, dialect.TypeCategoryInteger, first.Category, "unsigned metadata lost")
			require.Equal(t, 64, first.Width, "unsigned metadata lost")
			require.True(t, first.Unsigned, "unsigned metadata lost")
			second, ok := current.parse(current.signed)
			require.True(t, ok, "signed metadata was not recognised")
			require.Equal(t, 64, second.Width, "signed metadata changed")
			require.False(t, second.Unsigned, "signed metadata changed")
		})
	}
}

func TestScalarTypesRecogniseOnlyAdmittedNames(t *testing.T) {
	for _, current := range []struct {
		engine   string
		name     string
		category dialect.SQLTypeCategory
	}{
		{engine: engineprofile.Postgres, name: "TEXT", category: dialect.TypeCategoryText},
		{engine: engineprofile.CockroachDB, name: "character varying", category: dialect.TypeCategoryText},
		{engine: engineprofile.MariaDB, name: "longblob", category: dialect.TypeCategoryBinary},
		{engine: engineprofile.ClickHouse, name: "Nullable(String)", category: dialect.TypeCategoryText},
		{engine: engineprofile.DuckDB, name: "TIMESTAMP WITH TIME ZONE", category: dialect.TypeCategoryTemporal},
		{engine: engineprofile.DuckDB, name: "INTEGER[]", category: dialect.TypeCategoryArray},
	} {
		reported, ok := fuzzScalarType(current.engine, current.name)
		require.True(t, ok, "%s %s", current.engine, current.name)
		require.Equal(t, current.category, reported.Category, "%s %s", current.engine, current.name)
	}
	_, ok := fuzzScalarType(engineprofile.SQLite, "uuid")
	require.False(t, ok, "SQLite has no shared scalar names")
	_, ok = fuzzScalarType(engineprofile.Postgres, "geometry")
	require.False(t, ok, "an unknown name was guessed")
}

func TestOracleWireSettingFollowsTheDriverAndResult(t *testing.T) {
	t.Parallel()
	const setting = "output_format_native_use_flattened_dynamic_and_json_serialization"
	suite := FuzzSuite{Engine: engineprofile.ClickHouse, Dialect: func() dialect.Dialect { return dialect_engine_clickhouse.New() }}
	details := fuzzGenerate(t.Context(), t, suite, "CREATE TABLE docs(data JSON) ENGINE=Memory;",
		"-- sgl.query(List, many, dynamic: runtime)\nSELECT * FROM docs;")
	query := details.Report.Queries[0]
	require.NotNil(t, query.CountTemplate)
	render := func(query *emit.AnalysedQuery, template emit.SQLTemplate) string {
		t.Helper()
		result, err := suite.renderSQL(query, template)
		require.NoError(t, err)
		return result.SQL
	}
	require.Contains(t, render(query, query.Template), setting+" = 1")
	require.NotContains(t, render(query, *query.CountTemplate), setting)
	suite.Engine = engineprofile.Postgres
	require.NotContains(t, render(query, query.Template), setting, "a different SQL driver opts out of the same wire hint")
}
