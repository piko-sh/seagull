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

package sqlite

import (
	"strings"

	"seagull.sh/seagull/internal/sqlmodel"
)

// queryTableSpellings maps each affinity to the type name SQLite declares for a column of
// a table created from a query. A blob affinity declares no type.
var queryTableSpellings = map[string]string{
	typeNameInteger: "INT",
	typeNameText:    "TEXT",
	typeNameReal:    "REAL",
	typeNameNumeric: "NUM",
	typeNameBlob:    "",
}

// QueryTableColumnType returns SQLite's declared type for a CREATE TABLE AS result
// column.
//
// A copied column uses its affinity name. Other expressions have no declared type.
//
// Takes source (*sqlmodel.Column) which is the column the query copies, or nil.
//
// Returns sqlmodel.SQLType which is the declared type, normalised as a declaration read
// back from the database is.
func (*Dialect) QueryTableColumnType(source *sqlmodel.Column) sqlmodel.SQLType {
	if source == nil {
		return normaliseTypeName("")
	}
	return normaliseTypeName(queryTableSpellings[affinityName(strings.ToLower(source.SQLType.EngineName))])
}
