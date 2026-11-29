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
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit"
)

func applyDDL(t *testing.T, sql string) (*ast.SchemaChange, error) {
	t.Helper()
	engine := New()
	statements, err := engine.ParseStatements(t.Context(), sql)
	require.NoError(t, err)
	require.Len(t, statements, 1)
	return declaredOnly(engine.ApplyDDL(t.Context(), nil, statements[0]))
}

func declaredOnly(mutation *ast.SchemaChange, err error) (*ast.SchemaChange, error) {
	table := mutation.CreatedTable()
	if table == nil {
		return mutation, err
	}
	table.Columns = slices.DeleteFunc(table.Columns, func(column sqlmodel.Column) bool {
		return column.GeneratedKind == sqlmodel.GeneratedKindEngine
	})
	return mutation, err
}

func TestDDL_CreateTableSimpleMergeTree(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE users (
			id UInt64,
			email String,
			created_at DateTime
		) ENGINE = MergeTree() ORDER BY id
	`)
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, ast.MutationCreateTable, mutation.Kind())
	table := mutation.CreatedTable()
	assert.Equal(t, "users", table.Table.Name)
	require.Len(t, table.Columns, 3)
	assert.Equal(t, "id", table.Columns[0].Name)
	assert.Equal(t, sqlmodel.TypeCategoryInteger, table.Columns[0].SQLType.Category)
	assert.False(t, table.Columns[0].Nullable)
	assert.Equal(t, "email", table.Columns[1].Name)
	assert.Equal(t, sqlmodel.TypeCategoryText, table.Columns[1].SQLType.Category)

	assert.Equal(t, []string{"id"}, table.PrimaryKey)
	assert.Contains(t, table.EngineSpecific, "ENGINE")
	assert.Contains(t, table.EngineSpecific, "ORDER_BY")
}

func TestDDL_CreateTableWithNullableColumns(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE accounts (
			id UInt64,
			label Nullable(String),
			balance Decimal(18, 4)
		) ENGINE = MergeTree() ORDER BY id
	`)
	require.NoError(t, err)
	table := mutation.CreatedTable()
	require.Len(t, table.Columns, 3)
	assert.False(t, table.Columns[0].Nullable, "id not nullable")
	assert.True(t, table.Columns[1].Nullable, "Nullable(String) sets the flag")
	assert.Equal(t, sqlmodel.TypeCategoryText, table.Columns[1].SQLType.Category)
	assert.Equal(t, sqlmodel.TypeCategoryDecimal, table.Columns[2].SQLType.Category)
}

func TestDDL_CreateTableWithArrayColumn(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE events (
			id UUID,
			tags Array(String)
		) ENGINE = MergeTree() ORDER BY id
	`)
	require.NoError(t, err)
	require.Len(t, mutation.CreatedTable().Columns, 2)
	tagsColumn := mutation.CreatedTable().Columns[1]
	assert.Equal(t, sqlmodel.TypeCategoryArray, tagsColumn.SQLType.Category)
	require.NotNil(t, tagsColumn.SQLType.ElementType)
	assert.Equal(t, sqlmodel.TypeCategoryText, tagsColumn.SQLType.ElementType.Category)
}

func TestDDL_CreateTableWithSchemaQualification(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE analytics.events (
			id UInt64,
			ts DateTime
		) ENGINE = MergeTree() ORDER BY (ts, id)
	`)
	require.NoError(t, err)
	table := mutation.CreatedTable()
	assert.Equal(t, "analytics", table.Table.Schema)
	assert.Equal(t, "events", table.Table.Name)
	assert.Equal(t, []string{"ts", "id"}, table.PrimaryKey)
}

func TestDDL_CreateTableWithPartitionByAndTTL(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE logs (
			id UInt64,
			ts DateTime
		) ENGINE = MergeTree()
		PARTITION BY toYYYYMM(ts)
		ORDER BY id
		TTL ts + INTERVAL 30 DAY
	`)
	require.NoError(t, err)
	table := mutation.CreatedTable()
	assert.Contains(t, table.EngineSpecific, "PARTITION_BY")
	assert.Contains(t, table.EngineSpecific, "TTL")
	assert.Contains(t, table.EngineSpecific, "ORDER_BY")
}

func TestDDL_CreateTableExplicitPrimaryKey(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE products (
			id UInt64,
			sku String,
			PRIMARY KEY (id)
		) ENGINE = MergeTree() ORDER BY id
	`)
	require.NoError(t, err)
	assert.Equal(t, []string{"id"}, mutation.CreatedTable().PrimaryKey)
}

func TestDDL_CreateTableIfNotExists(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE IF NOT EXISTS items (
			id UInt64
		) ENGINE = Log
	`)
	require.NoError(t, err)
	assert.Equal(t, "items", mutation.CreatedTable().Table.Name)
}

func TestDDL_CreateTableWithDefault(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE settings (
			id UInt64,
			created_at DateTime DEFAULT now(),
			label String DEFAULT 'unset'
		) ENGINE = MergeTree() ORDER BY id
	`)
	require.NoError(t, err)
	table := mutation.CreatedTable()
	require.Len(t, table.Columns, 3)
	assert.False(t, table.Columns[0].HasDefault)
	assert.True(t, table.Columns[1].HasDefault)
	assert.True(t, table.Columns[2].HasDefault)
}

func TestDDL_DropTable(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "DROP TABLE IF EXISTS users")
	require.NoError(t, err)
	assert.Equal(t, ast.MutationDropTable, mutation.Kind())
	assert.Equal(t, "users", mutation.Op.(*ast.DropTable).Relation.Name)
}

func TestDDL_AlterAddColumn(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE users ADD COLUMN email Nullable(String)")
	require.NoError(t, err)
	assert.Equal(t, ast.MutationAlterTableAddColumn, mutation.Kind())
	added := testkit.RequireType[*ast.AddColumn](t, mutation.Op)
	require.Len(t, added.Columns, 1)
	assert.Equal(t, "email", added.Columns[0].Name)
	assert.True(t, added.Columns[0].Nullable)
}

func TestDDL_AlterDropColumn(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE users DROP COLUMN email")
	require.NoError(t, err)
	drop := testkit.RequireType[*ast.DropColumn](t, mutation.Op)
	assert.Equal(t, "email", drop.Name)
}

func TestDDL_AlterModifyColumn(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE users MODIFY COLUMN id UInt64")
	require.NoError(t, err)
	assert.Equal(t, ast.MutationAlterTableAlterColumn, mutation.Kind())
	assert.Equal(t, "id", mutation.Op.(*ast.AlterColumn).Column)
}

func TestDDL_AlterRenameColumn(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE users RENAME COLUMN old_name TO new_name")
	require.NoError(t, err)
	rename := testkit.RequireType[*ast.RenameColumn](t, mutation.Op)
	assert.Equal(t, "old_name", rename.From)
	assert.Equal(t, "new_name", rename.To)
}

func TestDDL_AlterUpdate(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE users UPDATE name = 'unknown' WHERE id = 1")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	action := testkit.RequireType[*ast.AsyncDataUpdate](t, mutation.Op)
	assert.Equal(t, ast.MutationAsyncDataUpdate, mutation.Kind())
	assert.Equal(t, "users", action.Target.Name)
	assert.Contains(t, action.Body, "name")
	assert.Contains(t, action.Body, "WHERE")
}

func TestDDL_AlterDelete(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE users DELETE WHERE id = 1")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	action := testkit.RequireType[*ast.AsyncDataDelete](t, mutation.Op)
	assert.Equal(t, ast.MutationAsyncDataDelete, mutation.Kind())
	assert.Equal(t, "users", action.Target.Name)
	assert.Contains(t, action.Body, "WHERE")
}

func TestDDL_AlterTableOnCluster(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE users ON CLUSTER my_cluster ADD COLUMN age UInt8")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, "my_cluster", mutation.Op.(*ast.AddColumn).Cluster)
}

func TestDDL_CreateTableOnCluster(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE TABLE replicated_users ON CLUSTER prod (id UInt64) ENGINE = MergeTree ORDER BY id")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, "prod", mutation.CreatedTable().EngineSpecific["ON_CLUSTER"])
}

func TestDDL_DropTableOnClusterWithSync(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "DROP TABLE IF EXISTS x ON CLUSTER c SYNC")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, "c", mutation.Op.(*ast.DropTable).Cluster)
}

func TestDDL_AlterTablePartitionOps(t *testing.T) {
	t.Parallel()

	for _, source := range []string{
		"ALTER TABLE events FREEZE PARTITION '2026-01'",
		"ALTER TABLE events UNFREEZE PARTITION '2026-01' WITH NAME 'backup'",
		"ALTER TABLE events DETACH PARTITION '2026-01'",
		"ALTER TABLE events ATTACH PARTITION '2026-01'",
		"ALTER TABLE events DROP PARTITION '2026-01'",
		"ALTER TABLE events MOVE PARTITION '2026-01' TO DISK 'cold'",
		"ALTER TABLE events FETCH PARTITION '2026-01' FROM '/clickhouse/tables/events'",
	} {
		_, err := applyDDL(t, source)
		assert.NoError(t, err, "failed to parse: %s", source)
	}
}

func TestDDL_AlterMaterializeVariants(t *testing.T) {
	t.Parallel()

	for _, source := range []string{
		"ALTER TABLE t MATERIALIZE COLUMN c",
		"ALTER TABLE t MATERIALIZE INDEX i",
		"ALTER TABLE t MATERIALIZE PROJECTION p",
		"ALTER TABLE t MATERIALIZE TTL",
		"ALTER TABLE t MATERIALIZE STATISTICS s",
	} {
		_, err := applyDDL(t, source)
		assert.NoError(t, err, "failed to parse: %s", source)
	}
}

func TestDDL_AlterTableMultiActionIndexAndColumn(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE t ADD INDEX i col TYPE bloom_filter GRANULARITY 1, ADD COLUMN new_col UInt32")
	require.NoError(t, err)
	require.NotNil(t, mutation)

	allMutations := append([]*ast.SchemaChange{mutation}, mutation.AdditionalMutations...)
	foundColumn := false
	for _, candidate := range allMutations {
		if candidate == nil {
			continue
		}
		if candidate.Kind() == ast.MutationAlterTableAddColumn {
			foundColumn = true
			break
		}
	}
	assert.True(t, foundColumn, "ADD COLUMN action lost after ADD INDEX")
}

func TestDDL_CreateView(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE VIEW v AS SELECT id FROM t")
	require.NoError(t, err)
	assert.Equal(t, ast.MutationCreateView, mutation.Kind())
	assert.Equal(t, "v", mutation.Op.(*ast.CreateView).View.Name)
}

func TestDDL_CreateMaterializedView(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE MATERIALIZED VIEW mv
		ENGINE = MergeTree() ORDER BY id
		AS SELECT id FROM t
	`)
	require.NoError(t, err)
	assert.Equal(t, ast.MutationCreateView, mutation.Kind())
	assert.Equal(t, "true", mutation.Op.(*ast.CreateView).EngineSpecific["MATERIALIZED"])
}

func TestDDL_CreateDatabase(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE DATABASE analytics")
	require.NoError(t, err)
	operation := testkit.RequireType[*ast.CreateSchema](t, mutation.Op)
	assert.Equal(t, "analytics", operation.Name)
}

func TestDDL_DropDatabase(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "DROP DATABASE IF EXISTS analytics")
	require.NoError(t, err)
	operation := testkit.RequireType[*ast.DropSchema](t, mutation.Op)
	assert.Equal(t, "analytics", operation.Name)
}

func TestDDL_RenameTable(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "RENAME TABLE old TO new")
	require.NoError(t, err)
	assert.Equal(t, ast.MutationAlterTableRenameTable, mutation.Kind())
	renameRelation := testkit.RequireType[*ast.RenameRelation](t, mutation.Op)
	assert.Equal(t, "old", renameRelation.Table.Name)
	assert.Equal(t, "new", renameRelation.NewName)
}

func TestDDL_TruncateOptimizeSystemNoOps(t *testing.T) {
	t.Parallel()

	for _, sql := range []string{
		"TRUNCATE TABLE t",
		"OPTIMIZE TABLE t FINAL",
		"SYSTEM FLUSH LOGS",
		"USE analytics",
		"SHOW TABLES",
		"SET max_threads = 4",
	} {
		t.Run(sql, func(t *testing.T) {
			t.Parallel()
			mutation, err := applyDDL(t, sql)
			require.NoError(t, err)
			assert.Nil(t, mutation, "expected catalogue no-op")
		})
	}
}

func TestDDL_CreateTableColumnNotNullSuffix(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE accounts (
			id UInt64 NOT NULL,
			label String NULL,
			email String
		) ENGINE = MergeTree() ORDER BY id
	`)
	require.NoError(t, err)
	table := mutation.CreatedTable()
	require.Len(t, table.Columns, 3)
	assert.False(t, table.Columns[0].Nullable, "Int64 NOT NULL stays non-nullable")
	assert.True(t, table.Columns[1].Nullable, "String NULL promotes to nullable")
	assert.False(t, table.Columns[2].Nullable, "bare String remains non-nullable")
}

func TestDDL_CreateTableAsSelect(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE TABLE summary AS SELECT id, name FROM users")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	table := mutation.CreatedTable()
	assert.Equal(t, "summary", table.Table.Name)
	require.Len(t, table.Columns, 2, "CTAS body should populate columns from SELECT")
	assert.Equal(t, "id", table.Columns[0].Name)
	assert.Equal(t, "name", table.Columns[1].Name)
}

func TestDDL_CreateTableAsSourceTable(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE TABLE clone AS analytics.events ENGINE = MergeTree() ORDER BY id")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	table := mutation.CreatedTable()
	require.Len(t, table.CopiedTables, 1)
	assert.Equal(t, sqlmodel.TableName{Schema: "analytics", Name: "events"}, table.CopiedTables[0].Table)
	assert.True(t, table.CopiedTables[0].Keys, "a clone copies the source's keys and constraints")
}

func TestDDL_CreateTableReplacingMergeTreeCapturesVersion(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE events (
			id UInt64,
			ts DateTime,
			version UInt64,
			is_deleted UInt8
		) ENGINE = ReplacingMergeTree(version, is_deleted) ORDER BY id
	`)
	require.NoError(t, err)
	table := mutation.CreatedTable()
	assert.Equal(t, "version", table.EngineSpecific["MERGETREE_VERSION_COLUMN"])
	assert.Equal(t, "is_deleted", table.EngineSpecific["MERGETREE_IS_DELETED_COLUMN"])
}

func TestDDL_CreateTableCollapsingMergeTreeCapturesSign(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE transactions (
			id UInt64,
			sign Int8
		) ENGINE = CollapsingMergeTree(sign) ORDER BY id
	`)
	require.NoError(t, err)
	assert.Equal(t, "sign", mutation.CreatedTable().EngineSpecific["MERGETREE_SIGN_COLUMN"])
}

func TestDDL_CreateTableVersionedCollapsingMergeTree(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE transactions (
			id UInt64,
			sign Int8,
			ver UInt32
		) ENGINE = VersionedCollapsingMergeTree(sign, ver) ORDER BY id
	`)
	require.NoError(t, err)
	table := mutation.CreatedTable()
	assert.Equal(t, "sign", table.EngineSpecific["MERGETREE_SIGN_COLUMN"])
	assert.Equal(t, "ver", table.EngineSpecific["MERGETREE_VERSION_COLUMN"])
}

func TestDDL_CreateTableSummingMergeTree(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE totals (
			id UInt64,
			revenue UInt64,
			impressions UInt64
		) ENGINE = SummingMergeTree((revenue, impressions)) ORDER BY id
	`)
	require.NoError(t, err)
	assert.Contains(t, mutation.CreatedTable().EngineSpecific["MERGETREE_SUMMING_COLUMNS"], "revenue")
}

func TestDDL_CreateTableReplicatedMergeTree(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE TABLE shards (
			id UInt64
		) ENGINE = ReplicatedMergeTree('/clickhouse/tables/shard1', 'replica_a') ORDER BY id
	`)
	require.NoError(t, err)
	table := mutation.CreatedTable()
	assert.Equal(t, "'/clickhouse/tables/shard1'", table.EngineSpecific["MERGETREE_ZOO_PATH"])
	assert.Equal(t, "'replica_a'", table.EngineSpecific["MERGETREE_REPLICA_NAME"])
}

func TestDDL_CreateDictionaryStructured(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE DICTIONARY country_codes (
			code UInt16,
			name String
		)
		PRIMARY KEY code
		SOURCE(HTTP(url 'http://example.com/codes'))
		LAYOUT(HASHED())
		LIFETIME(MIN 60 MAX 300)
	`)
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, ast.MutationCreateDictionary, mutation.Kind())
	createDictionary := testkit.RequireType[*ast.CreateDictionary](t, mutation.Op)
	assert.Equal(t, "country_codes", createDictionary.Dictionary.Name)
	require.Len(t, createDictionary.Columns, 2)
	assert.Equal(t, "code", createDictionary.Columns[0].Name)
	assert.Equal(t, []string{"code"}, createDictionary.PrimaryKey)
	assert.Contains(t, createDictionary.Source, "HTTP")
	assert.Contains(t, createDictionary.Layout, "HASHED")
	assert.Equal(t, "MIN 60 MAX 300", createDictionary.Lifetime)
}

func TestDDL_CreateDictionarySimpleLifetime(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE DICTIONARY codes (id UInt64, name String)
		PRIMARY KEY id
		SOURCE(FILE(path '/var/data.csv'))
		LAYOUT(FLAT())
		LIFETIME(300)
	`)
	require.NoError(t, err)
	assert.Equal(t, "300", mutation.Op.(*ast.CreateDictionary).Lifetime)
}

func TestDDL_DropDictionary(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "DROP DICTIONARY IF EXISTS country_codes")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, ast.MutationDropDictionary, mutation.Kind())
	assert.Equal(t, "country_codes", mutation.Op.(*ast.DropDictionary).Dictionary.Name)
}

func TestDDL_ExchangeTables(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "EXCHANGE TABLES analytics.events_new AND analytics.events_old")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, ast.MutationExchangeTables, mutation.Kind())
	exchangeTables := testkit.RequireType[*ast.ExchangeTables](t, mutation.Op)
	assert.Equal(t, "analytics", exchangeTables.Left.Schema)
	assert.Equal(t, "events_new", exchangeTables.Left.Name)
	assert.Equal(t, "analytics", exchangeTables.Right.Schema)
	assert.Equal(t, "events_old", exchangeTables.Right.Name)
}

func TestDDL_ExchangeTablesOnCluster(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "EXCHANGE TABLES a AND b ON CLUSTER c")
	require.NoError(t, err)
	exchangeTables := testkit.RequireType[*ast.ExchangeTables](t, mutation.Op)
	assert.Equal(t, "a", exchangeTables.Left.Name)
	assert.Equal(t, "b", exchangeTables.Right.Name)
	assert.Equal(t, "c", exchangeTables.Cluster)
}

func TestCreateFunction_LambdaBody_Literal(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE FUNCTION fortytwo AS () -> 42")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	require.Equal(t, ast.MutationCreateFunction, mutation.Kind())
	routine := testkit.RequireType[*ast.CreateFunction](t, mutation.Op)
	require.NotNil(t, routine.Function)
	assert.Equal(t, "fortytwo", routine.Function.Name)
	assert.NotNil(t, routine.Function.Body)
	assert.Empty(t, routine.Function.BodyParameters)

	assert.Equal(t, sqlmodel.TypeCategoryUnknown, routine.Function.ReturnType.Category)
}

func TestCreateFunction_LambdaBody_SingleParam(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE FUNCTION twice AS x -> x * 2")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	routine := testkit.RequireType[*ast.CreateFunction](t, mutation.Op)
	require.NotNil(t, routine.Function)
	assert.Equal(t, "twice", routine.Function.Name)
	assert.NotNil(t, routine.Function.Body)
	assert.Equal(t, []string{"x"}, routine.Function.BodyParameters)
}

func TestCreateFunction_LambdaBody_MultiParam(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE FUNCTION addxy AS (x, y) -> x + y")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	routine := testkit.RequireType[*ast.CreateFunction](t, mutation.Op)
	require.NotNil(t, routine.Function)
	assert.Equal(t, "addxy", routine.Function.Name)
	assert.NotNil(t, routine.Function.Body)
	assert.Equal(t, []string{"x", "y"}, routine.Function.BodyParameters)
}

func TestCreateFunction_LegacyNoAS_Backwards(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE FUNCTION legacy")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	routine := testkit.RequireType[*ast.CreateFunction](t, mutation.Op)
	require.NotNil(t, routine.Function)
	assert.Equal(t, "legacy", routine.Function.Name)
	assert.Nil(t, routine.Function.Body)
}

func TestCreateFunction_FunctionCallInBody(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE FUNCTION lengthof AS arr -> arrayLength(arr)")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	routine := testkit.RequireType[*ast.CreateFunction](t, mutation.Op)
	require.NotNil(t, routine.Function)
	require.NotNil(t, routine.Function.Body)
	assert.Equal(t, []string{"arr"}, routine.Function.BodyParameters)
	body, ok := mutation.Op.(*ast.CreateFunction).Function.Body.(*ast.FunctionCallExpression)
	require.True(t, ok, "body should be a function call expression")
	assert.Equal(t, "arrayLength", body.FunctionName)
	require.Len(t, body.Arguments, 1)
	columnReference, ok := body.Arguments[0].(*ast.ColumnRefExpression)
	require.True(t, ok, "argument should be a column reference")
	assert.Equal(t, "arr", columnReference.ColumnName)
}

func TestInferPrimaryKeyFromOrderBy_ParenAwareSplit(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		orderBy  string
		expected []string
	}{
		{
			name:     "single column",
			orderBy:  "id",
			expected: []string{"id"},
		},
		{
			name:     "plain column list",
			orderBy:  "(a, b, c)",
			expected: []string{"a", "b", "c"},
		},
		{
			name:     "multi-arg function call kept intact",
			orderBy:  "(cityHash64(a, b), c)",
			expected: []string{"cityHash64(a,", "c"},
		},
		{
			name:     "direction qualifier dropped",
			orderBy:  "(a DESC, b ASC)",
			expected: []string{"a", "b"},
		},
		{
			name:     "nested function calls",
			orderBy:  "(toStartOfHour(ts), cityHash64(a, b))",
			expected: []string{"toStartOfHour(ts)", "cityHash64(a,"},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(subtest *testing.T) {
			subtest.Parallel()
			assert.Equal(subtest, testCase.expected, inferPrimaryKeyFromOrderBy(testCase.orderBy))
		})
	}
}

func TestModifyColumn_MalformedSubActionErrors(t *testing.T) {
	t.Parallel()

	_, err := applyDDL(t, `ALTER TABLE t MODIFY COLUMN c RESET notsetting`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SETTING")
}

func TestDictionaryLifetime_MinWithoutMax(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `
		CREATE DICTIONARY d (id UInt64, name String)
		PRIMARY KEY id
		SOURCE(HTTP(url 'http://example.com/codes'))
		LAYOUT(HASHED())
		LIFETIME(MIN 300)
	`)
	require.NoError(t, err)
	require.NotNil(t, mutation)
	lifetime := mutation.Op.(*ast.CreateDictionary).Lifetime
	assert.Equal(t, "MIN 300", lifetime)
	assert.NotContains(t, lifetime, "MAX ")
}

func TestDDL_CreateTableWithoutColumnList(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		wantEngine     map[string]string
		name           string
		sql            string
		wantSourceName string
		wantColumns    []string
	}{
		{
			name:        "engine clauses before AS SELECT",
			sql:         "CREATE TABLE summary ENGINE = MergeTree() ORDER BY id AS SELECT id, name FROM users",
			wantColumns: []string{"id", "name"},
			wantEngine:  map[string]string{"ENGINE": "MergeTree()"},
		},
		{
			name:        "EMPTY before AS SELECT",
			sql:         "CREATE TABLE summary ENGINE = Memory EMPTY AS SELECT id FROM users",
			wantColumns: []string{"id"},
			wantEngine:  map[string]string{"ENGINE": "Memory", "EMPTY": "true"},
		},
		{
			name:        "AS WITH body",
			sql:         "CREATE TABLE summary ENGINE = Memory AS WITH active AS (SELECT id FROM users) SELECT id FROM active",
			wantColumns: []string{"id"},
			wantEngine:  map[string]string{"ENGINE": "Memory"},
		},
		{
			name:           "AS source table followed by engine clauses",
			sql:            "CREATE TABLE clone AS events ENGINE = Memory",
			wantColumns:    nil,
			wantSourceName: "events",
			wantEngine:     map[string]string{"ENGINE": "Memory"},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mutation, err := applyDDL(t, testCase.sql)
			require.NoError(t, err)
			require.NotNil(t, mutation)

			names := make([]string, 0, len(mutation.CreatedTable().Columns))
			for _, column := range mutation.CreatedTable().Columns {
				names = append(names, column.Name)
				assert.True(t, column.Nullable)
				assert.Equal(t, sqlmodel.TypeCategoryUnknown, column.SQLType.Category)
			}
			if testCase.wantColumns == nil {
				assert.Empty(t, names)
			} else {
				assert.Equal(t, testCase.wantColumns, names)
			}
			sourceName := ""
			if len(mutation.CreatedTable().CopiedTables) > 0 {
				sourceName = mutation.CreatedTable().CopiedTables[0].Table.Name
			}
			assert.Equal(t, testCase.wantSourceName, sourceName)
			for key, value := range testCase.wantEngine {
				assert.Equal(t, value, mutation.CreatedTable().EngineSpecific[key], "engine clause %s", key)
			}
		})
	}
}

func TestDDL_CreateTableWithoutColumnListOrBodyFails(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		sql     string
		wantErr string
	}{
		{name: "engine clauses without AS", sql: "CREATE TABLE t ENGINE = Memory", wantErr: "expected '(' or AS"},
		{name: "malformed AS SELECT body", sql: "CREATE TABLE t ENGINE = Memory AS SELECT id FROM", wantErr: "analysing CREATE TABLE AS body"},
		{name: "AS SELECT body with an unclosed parenthesis", sql: "CREATE TABLE t ENGINE = Memory AS SELECT id FROM (SELECT 1", wantErr: "unmatched parenthesis"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mutation, err := applyDDL(t, testCase.sql)
			require.Error(t, err)
			assert.Nil(t, mutation)
			assert.Contains(t, err.Error(), testCase.wantErr)
		})
	}
}

func TestDDL_CreateTableWithColumnListIgnoresAsBody(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE TABLE t (id UInt64, label String) ENGINE = MergeTree() ORDER BY id AS SELECT 1, 'x'")
	require.NoError(t, err)
	table := mutation.CreatedTable()
	require.Len(t, table.Columns, 2)
	assert.Equal(t, "id", table.Columns[0].Name)
	assert.Equal(t, "label", table.Columns[1].Name)
	assert.Equal(t, "id", table.EngineSpecific["ORDER_BY"])
}

func TestDDL_MaterializedViewWithInlineEngineKeepsItsBody(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE MATERIALIZED VIEW mv ENGINE = MergeTree() ORDER BY id AS SELECT id, val * 2 AS doubled FROM src")
	require.NoError(t, err)
	view := testkit.RequireType[*ast.CreateView](t, mutation.Op)
	require.NotNil(t, view.Definition)
	require.Len(t, view.Definition.OutputColumns, 2)
	require.Equal(t, "id", view.Definition.OutputColumns[0].ColumnName)
	require.Equal(t, "doubled", view.Definition.OutputColumns[1].Name)
	require.Empty(t, view.Columns, "a view that declares no column names carries none")
	require.Equal(t, "MergeTree()", view.EngineSpecific["ENGINE"])
}

func TestDDL_OverDeepViewBodyIsReported(t *testing.T) {
	t.Parallel()

	const nesting = 40
	engine := New(Options.WithMaxParseDepth(nesting / 2))
	sql := "CREATE VIEW v AS SELECT " + strings.Repeat("(", nesting) + "1" + strings.Repeat(")", nesting) + " AS x FROM t"
	statements, err := engine.ParseStatements(t.Context(), sql)
	require.NoError(t, err)
	require.Len(t, statements, 1)

	mutation, err := engine.ApplyDDL(t.Context(), nil, statements[0])
	require.ErrorIs(t, err, dialectkit.ErrParseDepth)
	assert.Nil(t, mutation)
}

func TestDDL_DropFunction(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		sql      string
		wantName string
		wantErr  string
	}{
		{name: "plain", sql: "DROP FUNCTION f", wantName: "f"},
		{name: "IF EXISTS with cluster", sql: "DROP FUNCTION IF EXISTS g ON CLUSTER main", wantName: "g"},
		{name: "missing name", sql: "DROP FUNCTION", wantErr: "expected an identifier"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mutation, err := applyDDL(t, testCase.sql)
			if testCase.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), testCase.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, ast.MutationDropFunction, mutation.Kind())
			require.IsType(t, &ast.DropFunction{}, mutation.Op)
			dropFunction := testkit.RequireType[*ast.DropFunction](t, mutation.Op)
			assert.Equal(t, testCase.wantName, dropFunction.Name.Name)
			assert.Empty(t, dropFunction.Name.Schema)
		})
	}
}

func TestDDL_ViewBodiesThatAreNotSelectsKeepNoDefinition(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		sql  string
	}{
		{name: "view without a body", sql: "CREATE VIEW v AS"},
		{name: "view over a non-SELECT body", sql: "CREATE VIEW v AS VALUES (1)"},
		{name: "materialised view without AS", sql: "CREATE MATERIALIZED VIEW mv TO target"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mutation, err := applyDDL(t, testCase.sql)
			require.NoError(t, err)
			assert.Nil(t, mutation.QueryDefinition())
			assert.Empty(t, mutation.Op.(*ast.CreateView).Columns)
		})
	}
}

func TestColumnsTheEngineLeavesOutOfAStarAreHidden(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, `CREATE TABLE p (
		id UInt64,
		s String,
		doubled UInt64 ALIAS id * 2,
		loud String MATERIALIZED upper(s),
		raw String EPHEMERAL,
		fallback String DEFAULT 'x'
	) ENGINE = MergeTree ORDER BY id`)
	require.NoError(t, err)

	hidden := map[string]bool{}
	for index := range mutation.CreatedTable().Columns {
		hidden[mutation.CreatedTable().Columns[index].Name] = mutation.CreatedTable().Columns[index].Hidden
	}
	require.Equal(t, map[string]bool{"id": false, "s": false, "doubled": true, "loud": true, "raw": true, "fallback": false}, hidden)
}

func TestDDL_RecordsHowAStatementReplays(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		sql   string
		check func(t *testing.T, mutation *ast.SchemaChange)
	}{
		{
			name: "ADD COLUMN IF NOT EXISTS AFTER",
			sql:  "ALTER TABLE t ADD COLUMN IF NOT EXISTS m Int32 AFTER a",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				added := testkit.RequireType[*ast.AddColumn](t, mutation.Op)
				require.True(t, added.IfNotExists)
				require.Equal(t, ast.Placement{Anchor: "a", Kind: ast.PlacementAfter}, added.Placement)
			},
		},
		{
			name: "MODIFY COLUMN IF EXISTS FIRST",
			sql:  "ALTER TABLE t MODIFY COLUMN IF EXISTS c Int64 FIRST",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				require.Equal(t, ast.MutationAlterTableAlterColumn, mutation.Kind())
				altered := testkit.RequireType[*ast.AlterColumn](t, mutation.Op)
				require.True(t, altered.IfColumnExists)
				require.Equal(t, ast.Placement{Anchor: "", Kind: ast.PlacementFirst}, altered.Placement)
			},
		},
		{
			name: "RENAME TABLE across databases moves the table",
			sql:  "RENAME TABLE app.a TO archive.b",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				require.Equal(t, ast.MutationAlterTableRenameTable, mutation.Kind())
				require.Equal(t, "b", mutation.Op.(*ast.RenameRelation).NewName)
				require.Len(t, mutation.AdditionalMutations, 1)
				move := mutation.AdditionalMutations[0]
				require.Equal(t, ast.MutationAlterTableSetSchema, move.Kind())
				moveRelation := testkit.RequireType[*ast.MoveRelation](t, move.Op)
				require.Equal(t, "b", moveRelation.Table.Name)
				require.Equal(t, "archive", moveRelation.NewSchema)
			},
		},
		{
			name: "ADD COLUMN with a default AFTER",
			sql:  "ALTER TABLE t ADD COLUMN c2 Int64 DEFAULT 7 AFTER id",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				added := testkit.RequireType[*ast.AddColumn](t, mutation.Op)
				require.True(t, added.Columns[0].HasDefault)
				require.Equal(t, ast.Placement{Anchor: "id", Kind: ast.PlacementAfter}, added.Placement)
			},
		},
		{
			name: "ADD COLUMN of a Nullable type FIRST",
			sql:  "ALTER TABLE t ADD COLUMN c2 Nullable(Int64) FIRST",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				added := testkit.RequireType[*ast.AddColumn](t, mutation.Op)
				require.True(t, added.Columns[0].Nullable)
				require.Equal(t, ast.Placement{Anchor: "", Kind: ast.PlacementFirst}, added.Placement)
			},
		},
		{
			name: "ADD COLUMN of a Nullable type AFTER",
			sql:  "ALTER TABLE t ADD COLUMN c2 Nullable(Int64) AFTER id",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				require.Equal(t, ast.Placement{Anchor: "id", Kind: ast.PlacementAfter}, mutation.Op.(*ast.AddColumn).Placement)
			},
		},
		{
			name: "MODIFY COLUMN DEFAULT keeps the type",
			sql:  "ALTER TABLE t MODIFY COLUMN c1 DEFAULT 7",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				require.Equal(t, ast.MutationAlterTableAlterColumn, mutation.Kind())
				altered := testkit.RequireType[*ast.AlterColumn](t, mutation.Op)
				require.Equal(t, "c1", altered.Column)
				require.True(t, (altered.Action == ast.SetDefault(true)))
				require.Equal(t, ast.SetDefault(true), altered.Action)
			},
		},
		{
			name: "MODIFY COLUMN REMOVE DEFAULT",
			sql:  "ALTER TABLE t MODIFY COLUMN c1 REMOVE DEFAULT",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				require.Equal(t, ast.MutationAlterTableAlterColumn, mutation.Kind())
				require.True(t, (mutation.Op.(*ast.AlterColumn).Action == ast.SetDefault(false)))
			},
		},
		{
			name: "MODIFY COLUMN with a type redefines the column",
			sql:  "ALTER TABLE t MODIFY COLUMN c1 String",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				require.Equal(t, ast.MutationAlterTableAlterColumn, mutation.Kind())
				require.IsType(t, (*ast.ReplaceColumn)(nil), mutation.Op.(*ast.AlterColumn).Action)
			},
		},
		{
			name: "CREATE TABLE records a CHECK constraint",
			sql:  "CREATE TABLE t (id Int64, CONSTRAINT positive CHECK id >= 0, CONSTRAINT hint ASSUME id < 10) ENGINE = MergeTree ORDER BY id",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				table := mutation.CreatedTable()
				require.Len(t, table.Columns, 1)
				require.Len(t, table.Constraints, 1)
				require.Equal(t, "positive", table.Constraints[0].Name)
				require.Equal(t, sqlmodel.ConstraintCheck, table.Constraints[0].Kind)
			},
		},
		{
			name: "ADD CONSTRAINT CHECK",
			sql:  "ALTER TABLE t ADD CONSTRAINT positive CHECK id >= 0",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				constraint := testkit.RequireType[*ast.AddConstraint](t, mutation.Op)
				require.Len(t, constraint.Constraints, 1)
				require.Equal(t, "positive", constraint.Constraints[0].Name)
			},
		},
		{
			name: "DROP TABLE",
			sql:  "DROP TABLE v",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				require.Equal(t, ast.MutationDropTable, mutation.Kind())
			},
		},
		{
			name: "CREATE TABLE IF NOT EXISTS",
			sql:  "CREATE TABLE IF NOT EXISTS t (id Int32) ENGINE = MergeTree ORDER BY id",
			check: func(t *testing.T, mutation *ast.SchemaChange) {
				t.Helper()
				require.True(t, mutation.CreatedTable().IfNotExists)
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mutation, err := applyDDL(t, testCase.sql)
			require.NoError(t, err)
			testCase.check(t, mutation)
		})
	}
}

func TestTimeColumnsAreAcceptedInDDL(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "CREATE TABLE shifts (id UInt64, starts Time, ends Time64(6), paused Nullable(Time), "+
		"laps Array(Time64(3))) ENGINE = MergeTree ORDER BY id")
	require.NoError(t, err)
	require.Len(t, mutation.CreatedTable().Columns, 5)
	for _, column := range mutation.CreatedTable().Columns[1:3] {
		require.Equal(t, sqlmodel.TemporalKindTime, column.SQLType.Temporal, column.Name)
	}
	table := mutation.CreatedTable()
	require.True(t, table.Columns[3].Nullable)
	require.Equal(t, sqlmodel.TemporalKindTime, table.Columns[3].SQLType.Temporal)
	require.NotNil(t, table.Columns[4].SQLType.ElementType)
	require.Equal(t, sqlmodel.TemporalKindTime, table.Columns[4].SQLType.ElementType.Temporal)
}

func TestDropStatementsRecordWhetherTheySaidIfExists(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		sql          string
		wantKind     ast.MutationKind
		wantIfExists bool
	}{
		{name: "a table", sql: "DROP TABLE events", wantKind: ast.MutationDropTable, wantIfExists: false},
		{name: "a table IF EXISTS", sql: "DROP TABLE IF EXISTS db.events ON CLUSTER main SYNC", wantKind: ast.MutationDropTable, wantIfExists: true},
		{name: "a view", sql: "DROP VIEW recent", wantKind: ast.MutationDropView, wantIfExists: false},
		{name: "a view IF EXISTS", sql: "DROP VIEW IF EXISTS recent", wantKind: ast.MutationDropView, wantIfExists: true},
		{name: "a database", sql: "DROP DATABASE analytics", wantKind: ast.MutationDropSchema, wantIfExists: false},
		{name: "a database IF EXISTS", sql: "DROP DATABASE IF EXISTS analytics", wantKind: ast.MutationDropSchema, wantIfExists: true},
		{name: "a function", sql: "DROP FUNCTION double", wantKind: ast.MutationDropFunction, wantIfExists: false},
		{name: "a function IF EXISTS", sql: "DROP FUNCTION IF EXISTS double ON CLUSTER main", wantKind: ast.MutationDropFunction, wantIfExists: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			mutation, err := applyDDL(t, testCase.sql)
			require.NoError(t, err)
			require.NotNil(t, mutation)
			assert.Equal(t, testCase.wantKind, mutation.Kind())
			assert.Equal(t, testCase.wantIfExists, mutation.ConditionalDrop())
		})
	}
}
