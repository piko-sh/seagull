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

type (
	// AddedTablePart defines a projection or skipping index in CREATE TABLE or ALTER TABLE.
	AddedTablePart = ast.AddedTablePart

	// DroppedTablePart removes a projection or skipping index.
	DroppedTablePart = ast.DroppedTablePart

	// MaterializePart identifies the part and optional partition of a MATERIALIZE action.
	MaterializePart = ast.MaterializePart

	// AddProjection describes ADD PROJECTION.
	AddProjection = ast.AddProjection

	// AddSkippingIndex describes ADD SKIPPING INDEX.
	AddSkippingIndex = ast.AddSkippingIndex

	// DropProjection describes DROP PROJECTION.
	DropProjection = ast.DropProjection

	// DropSkippingIndex describes DROP SKIPPING INDEX.
	DropSkippingIndex = ast.DropSkippingIndex

	// MaterializeProjection describes MATERIALIZE PROJECTION.
	MaterializeProjection = ast.MaterializeProjection

	// MaterializeIndex describes MATERIALIZE INDEX.
	MaterializeIndex = ast.MaterializeIndex

	// MaterializeColumn describes MATERIALIZE COLUMN.
	MaterializeColumn = ast.MaterializeColumn

	// MaterializeTTL describes MATERIALIZE TTL.
	MaterializeTTL = ast.MaterializeTTL

	// MaterializeStatistics describes MATERIALIZE STATISTICS.
	MaterializeStatistics = ast.MaterializeStatistics
)
