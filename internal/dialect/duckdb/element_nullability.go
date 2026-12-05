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

package duckdb

import "seagull.sh/seagull/internal/sqlmodel"

// HoldsNullElements reports that a list or a fixed-size array can hold NULL among its
// elements, and a map among its values, whatever the declared type says, because DuckDB
// has no way to declare them non-null. A map's keys are never NULL.
//
// Takes sqlType (sqlmodel.SQLType) which is the type asked about.
//
// Returns bool which is true for a list, an array or a map.
func (*Dialect) HoldsNullElements(sqlType sqlmodel.SQLType) bool {
	return sqlType.Category == sqlmodel.TypeCategoryArray || sqlType.Category == sqlmodel.TypeCategoryMap
}
