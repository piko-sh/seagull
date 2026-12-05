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

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/testkit"
)

func TestDDL_AlterAddProjection(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events ADD PROJECTION p_user (SELECT user_id, count() GROUP BY user_id)")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.AddProjection](t, mutation.Op)
	assert.Equal(t, "p_user", part.Name)
	assert.Contains(t, part.Query, "user_id")
}

func TestDDL_AlterDropProjection(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events DROP PROJECTION p_user")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.DropProjection](t, mutation.Op)
	assert.Equal(t, "p_user", part.Name)
}

func TestDDL_AlterMaterializeProjection(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events MATERIALIZE PROJECTION p_user IN PARTITION '2026-01'")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.MaterializeProjection](t, mutation.Op)
	assert.Equal(t, "p_user", part.Name)
	assert.Contains(t, part.Partition, "2026-01")
}

func TestDDL_AlterAddSkippingIndex(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events ADD INDEX idx col TYPE bloom_filter(0.01) GRANULARITY 2")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.AddSkippingIndex](t, mutation.Op)
	assert.Equal(t, "idx", part.Name)
	assert.Equal(t, "col", part.Expression)
	assert.Contains(t, part.Type, "bloom_filter")
	assert.Equal(t, "2", part.Granularity)
}

func TestDDL_AlterDropSkippingIndex(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events DROP INDEX idx")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.DropSkippingIndex](t, mutation.Op)
	assert.Equal(t, "idx", part.Name)
}

func TestDDL_AlterMaterializeIndex(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events MATERIALIZE INDEX idx")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.MaterializeIndex](t, mutation.Op)
	assert.Equal(t, "idx", part.Name)
}

func TestDDL_AlterAddConstraint(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events ADD CONSTRAINT chk_age CHECK age >= 0")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, ast.MutationAlterTableAddConstraint, mutation.Kind())
	constraint := testkit.RequireType[*ast.AddConstraint](t, mutation.Op)
	assert.Equal(t, "chk_age", constraint.ConstraintName)
	assert.Contains(t, constraint.Check, "age")
}

func TestDDL_AlterDropConstraint(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events DROP CONSTRAINT chk_age")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, ast.MutationAlterTableDropConstraint, mutation.Kind())
	assert.Equal(t, "chk_age", mutation.Op.(*ast.DropConstraint).Name)
}

func TestDDL_AlterAddStatistics(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events ADD STATISTICS a, b TYPE tdigest, uniq")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.AddStatistics](t, mutation.Op)
	assert.Equal(t, []string{"a", "b"}, part.Columns)
	assert.Equal(t, []string{"tdigest", "uniq"}, part.Types)
}

func TestDDL_AlterDropStatistics(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events DROP STATISTICS a, b")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.DropStatistics](t, mutation.Op)
	assert.Equal(t, []string{"a", "b"}, part.Columns)
}

func TestDDL_AlterModifyStatistics(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events MODIFY STATISTICS a TYPE tdigest")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.ModifyStatistics](t, mutation.Op)
	assert.Equal(t, []string{"a"}, part.Columns)
	assert.Equal(t, []string{"tdigest"}, part.Types)
}

func TestDDL_AlterMaterializeStatistics(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events MATERIALIZE STATISTICS a")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.MaterializeStatistics](t, mutation.Op)
	assert.Equal(t, []string{"a"}, part.Columns)
}

func TestDDL_AlterModifyQuery(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE mv MODIFY QUERY SELECT id, name FROM t")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.ModifyQuery](t, mutation.Op)
	assert.Contains(t, part.Query, "SELECT")
	assert.Contains(t, part.Query, "FROM")
}

func TestDDL_AlterModifyRefresh(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE mv MODIFY REFRESH EVERY 1 HOUR")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.ModifyRefresh](t, mutation.Op)
	assert.Equal(t, "REFRESH", part.Clause)
	assert.Equal(t, "EVERY", part.Schedule)
	assert.Contains(t, part.Interval, "HOUR")
}

func TestDDL_AlterModifySQLSecurity(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE mv MODIFY SQL SECURITY INVOKER")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.ModifyRefresh](t, mutation.Op)
	assert.Equal(t, "SQL_SECURITY", part.Clause)
	assert.Equal(t, "INVOKER", part.Security)
}

func TestDDL_AlterModifyDefiner(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE mv MODIFY DEFINER = admin")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.ModifyRefresh](t, mutation.Op)
	assert.Equal(t, "DEFINER", part.Clause)
	assert.Equal(t, "admin", part.Definer)
}

func TestDDL_AlterModifyColumnRemove(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events MODIFY COLUMN ts REMOVE TTL")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.ModifyColumnProperty](t, mutation.Op)
	assert.Equal(t, "ts", part.Column)
	assert.Equal(t, "TTL", part.Value)

	mutation, err = applyDDL(t, "ALTER TABLE events MODIFY COLUMN ts REMOVE DEFAULT")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	assert.Equal(t, ast.MutationAlterTableAlterColumn, mutation.Kind())
	altered := testkit.RequireType[*ast.AlterColumn](t, mutation.Op)
	assert.Equal(t, "ts", altered.Column)
	assert.True(t, (altered.Action == ast.SetDefault(false)))
}

func TestDDL_AlterModifyColumnModifyComment(t *testing.T) {
	t.Parallel()

	mutation, err := applyDDL(t, "ALTER TABLE events MODIFY COLUMN ts MODIFY COMMENT 'updated timestamp'")
	require.NoError(t, err)
	require.NotNil(t, mutation)
	part := testkit.RequireType[*ast.ModifyColumnProperty](t, mutation.Op)
	assert.Equal(t, "updated timestamp", part.Value)
}
