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

package mysqlparams

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// CheckDayIntervalResultTypes checks the result descriptor after binding a date or
// timestamp through database/sql. A literal NULL has a separate text descriptor.
func CheckDayIntervalResultTypes(t *testing.T, database *sql.DB, dayType, timestampType string) {
	t.Helper()
	const (
		shifted  = "SELECT ? + INTERVAL 1 DAY"
		boundDay = int64(20240102)
	)
	for _, test := range []struct {
		name       string
		query      string
		resultType string
		arguments  []any
	}{
		{name: "bound day", query: shifted, arguments: []any{boundDay}, resultType: dayType},
		{name: "bound timestamp", query: shifted, arguments: []any{time.Date(2024, 1, 2, 12, 0, 0, 0, time.UTC)}, resultType: timestampType},
		{name: "literal NULL", query: "SELECT NULL + INTERVAL 1 DAY", resultType: "CHAR"},
	} {
		t.Run(test.name, func(t *testing.T) {
			statement, err := database.PrepareContext(t.Context(), test.query)
			require.NoError(t, err)
			defer func() { require.NoError(t, statement.Close()) }()
			rows, err := statement.QueryContext(t.Context(), test.arguments...)
			require.NoError(t, err)
			defer func() { require.NoError(t, rows.Close()) }()
			columns, err := rows.ColumnTypes()
			require.NoError(t, err)
			require.Len(t, columns, 1)
			require.Equal(t, test.resultType, columns[0].DatabaseTypeName())
			require.True(t, rows.Next())
			var value any
			require.NoError(t, rows.Scan(&value))
			if len(test.arguments) == 0 {
				require.Nil(t, value)
			} else {
				require.NotNil(t, value)
			}
			require.False(t, rows.Next())
			require.NoError(t, rows.Err())
		})
	}
}
