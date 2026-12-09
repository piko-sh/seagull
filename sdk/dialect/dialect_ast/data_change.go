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

package dialect_ast

import (
	"seagull.sh/seagull/internal/dialect/ast"
)

const (
	// DataChangeInsert is an INSERT, or another statement that adds rows, such as an upsert.
	DataChangeInsert = ast.DataChangeInsert

	// DataChangeUpdate is an UPDATE.
	DataChangeUpdate = ast.DataChangeUpdate

	// DataChangeDelete is a DELETE.
	DataChangeDelete = ast.DataChangeDelete

	// DataChangeMerge is a MERGE, which may add, change and remove rows in one statement.
	DataChangeMerge = ast.DataChangeMerge
)

type (
	// DataChange is a set of the statements that change a table's rows.
	//
	// It names one statement, such as the kind of a parsed statement, or several, such as
	// the statements a dialect accepts a RETURNING clause on. The zero value is the empty
	// set.
	DataChange = ast.DataChange
)
