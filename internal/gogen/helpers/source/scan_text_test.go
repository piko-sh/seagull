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

package source

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParentTextOwnsTheLastDriverValue(t *testing.T) {
	t.Parallel()
	var last sglParentText
	buffer := []byte("first")
	require.NoError(t, last.Scan(buffer))
	first := string(last)
	copy(buffer, "other")
	require.Equal(t, "first", first)
	require.NoError(t, last.Scan(buffer))
	require.Equal(t, "other", string(last))
	clear(buffer)
	require.Equal(t, "other", string(last))
}

func TestParentTextMatchesDatabaseSQLStringConversion(t *testing.T) {
	t.Parallel()
	var last sglParentText
	for _, value := range []any{"driver text", []byte(nil), int64(-5), float64(3.25), true, struct{}{}} {
		var native sql.NullString
		want := native.Scan(value)
		err := last.Scan(value)
		if want != nil {
			require.EqualError(t, err, want.Error())
			continue
		}
		require.NoError(t, err)
		require.Equal(t, native.String, string(last))
	}
	require.EqualError(t, last.Scan(nil), "converting NULL to string is unsupported")
}
