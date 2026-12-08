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

package fuzzaccept

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitValuesInsertFindsTheRows(t *testing.T) {
	t.Parallel()

	insert, ok := SplitValuesInsert("INSERT INTO c (id, v) SETTINGS max_threads = 1 VALUES (1, 'x') garbage")
	require.True(t, ok)
	assert.Equal(t, "INSERT INTO c (id, v) SETTINGS max_threads = 1 VALUES", insert.Head)
	assert.Equal(t, "(1, 'x') garbage", insert.Rows)
	assert.Equal(t, "c", insert.Target)
	assert.Equal(t, []string{"id", "v"}, insert.Columns)

	formatted, ok := SplitValuesInsert("INSERT INTO c FORMAT Values (1, 'x')")
	require.True(t, ok)
	assert.Equal(t, "INSERT INTO c FORMAT Values", formatted.Head)
	assert.Nil(t, formatted.Columns)

	_, ok = SplitValuesInsert("INSERT INTO c SELECT 1, 'x'")
	assert.False(t, ok)
}

func TestCreateQueryFindsTheQueryAfterAS(t *testing.T) {
	t.Parallel()

	query, ok := CreateQuery("CREATE TABLE t ENGINE = Memory AS SELECT a.id AS x FROM a")
	require.True(t, ok)
	assert.Equal(t, "SELECT a.id AS x FROM a", query)

	_, ok = CreateQuery("CREATE TABLE t (id Int64) ENGINE = Memory")
	assert.False(t, ok)
	_, ok = CreateQuery("SELECT 1 AS x")
	assert.False(t, ok)
}
