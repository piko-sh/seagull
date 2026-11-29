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

package clickhouse

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/sqlmodel"
)

func TestATableEngineGivesItsVirtualColumnsAsHiddenColumns(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		statement string
		hidden    []string
	}{
		{name: "no engine clause makes a MergeTree table", statement: "CREATE TABLE t (id Int64) ORDER BY id", hidden: mergeTreeNames()},
		{name: "a partition key adds its value", statement: "CREATE TABLE t (id Int64, day Date) ENGINE = MergeTree PARTITION BY day ORDER BY id",
			hidden: append(mergeTreeNames(), partitionValueColumn)},
		{name: "an empty partition key adds none", statement: "CREATE TABLE t (id Int64) ENGINE = MergeTree PARTITION BY tuple() ORDER BY id",
			hidden: mergeTreeNames()},
		{name: "a declared column hides a virtual one", statement: "CREATE TABLE t (id Int64, _table String) ENGINE = Memory", hidden: []string{"_database"}},
		{name: "a Null table has none", statement: "CREATE TABLE t (id Int64) ENGINE = Null", hidden: nil},
		{name: "a Buffer table has its table's name", statement: "CREATE TABLE t (id Int64) ENGINE = Buffer(default, u, 1, 10, 100, 10000, 1000000, 10000000, 100000000)",
			hidden: []string{"_table"}},
		{name: "a Distributed table has its shard", statement: "CREATE TABLE t (id Int64) ENGINE = Distributed(default, default, u)",
			hidden: []string{"_shard_num", "_table", "_database"}},
		{name: "a File table has its file", statement: "CREATE TABLE t (id Int64) ENGINE = File(CSV)", hidden: []string{"_path", "_file", "_size", "_time", "_table"}},
		{name: "a copy without an engine keeps what it copies", statement: "CREATE TABLE t AS u", hidden: nil},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			engine := New()
			statements, err := engine.ParseStatements(t.Context(), testCase.statement)
			require.NoError(t, err)
			mutation, err := engine.ApplyDDL(t.Context(), nil, statements[0])
			require.NoError(t, err)
			var hidden []string
			for index := range mutation.CreatedTable().Columns {
				column := &mutation.CreatedTable().Columns[index]
				if column.Hidden {
					assert.True(t, column.IsGenerated, "%s is generated, so an INSERT cannot write it", column.Name)
					hidden = append(hidden, column.Name)
				}
			}
			assert.Equal(t, testCase.hidden, hidden)
		})
	}
}

func TestPartitionValueTypesFollowThePartitionKey(t *testing.T) {
	t.Parallel()

	day := sqlmodel.NewColumn("day", primitiveType(engineNameDate), false)
	region := sqlmodel.NewColumn("region", primitiveType(engineNameString), false)
	testCases := []struct {
		name      string
		partition string
		expected  sqlmodel.SQLType
	}{
		{name: "one column", partition: "day", expected: tupleOf([]sqlmodel.StructField{
			{Name: "_1", SQLType: day.SQLType, Positional: true}})},
		{name: "a tuple of columns", partition: "tuple(day, `region`)", expected: tupleOf([]sqlmodel.StructField{
			{Name: "_1", SQLType: day.SQLType, Positional: true}, {Name: "_2", SQLType: region.SQLType, Positional: true}})},
		{name: "an expression", partition: "toYYYYMM(day)", expected: sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, "")},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			sqlType, keyed := partitionValueType(testCase.partition, []sqlmodel.Column{day, region})
			require.True(t, keyed)
			assert.Equal(t, testCase.expected, sqlType)
		})
	}
}

func mergeTreeNames() []string {
	names := make([]string, 0, len(mergeTreeColumns))
	for _, column := range mergeTreeColumns {
		names = append(names, column.name)
	}
	return names
}
