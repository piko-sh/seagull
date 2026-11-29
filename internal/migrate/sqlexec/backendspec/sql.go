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

package backendspec

import "fmt"

// RenderTable returns a renderer that interpolates one table name or bind-parameter
// marker into SQL.
//
// Takes format (string) which is the SQL with one %s.
//
// Returns func(string) string which renders the SQL.
func RenderTable(format string) func(string) string {
	return func(table string) string {
		return fmt.Sprintf(format, table)
	}
}

// NumberedPlaceholder renders PostgreSQL's $N bind-parameter markers.
//
// Takes index (int) which is the 1-based parameter index.
//
// Returns string which is the marker.
func NumberedPlaceholder(index int) string {
	return fmt.Sprintf("$%d", index)
}

// OnConflictSeedInsert builds an idempotent INSERT statement using PostgreSQL's "ON
// CONFLICT (version) DO NOTHING" clause.
//
// Takes seedTable (string) which is the seed history table name.
// Takes versionPlaceholder (string) which is the parameter marker for the version column.
// Takes namePlaceholder (string) which is the parameter marker for the name column.
// Takes checksumPlaceholder (string) which is the parameter marker for the checksum
// column.
// Takes durationPlaceholder (string) which is the parameter marker for the duration_ms
// column.
//
// Returns string which is the complete INSERT statement.
func OnConflictSeedInsert(
	seedTable, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder string,
) string {
	return fmt.Sprintf(
		"INSERT INTO %s (version, name, checksum, duration_ms) VALUES (%s, %s, %s, %s) ON CONFLICT (version) DO NOTHING",
		seedTable, versionPlaceholder, namePlaceholder, checksumPlaceholder, durationPlaceholder,
	)
}

// RenderProbe returns a renderer that appends a bind-parameter marker to a query.
//
// Takes prefix (string) which is the query up to the marker.
//
// Returns func(string) string which renders the query for a marker.
func RenderProbe(prefix string) func(string) string {
	return func(placeholder string) string {
		return prefix + placeholder
	}
}

// QuestionPlaceholder renders the anonymous ? bind-parameter marker.
//
// Returns string which is always "?".
func QuestionPlaceholder(_ int) string {
	return "?"
}
