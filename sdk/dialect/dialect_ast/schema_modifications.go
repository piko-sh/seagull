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
	// AddStatistics describes ADD STATISTICS.
	AddStatistics = ast.AddStatistics

	// DropStatistics describes DROP STATISTICS.
	DropStatistics = ast.DropStatistics

	// ModifyStatistics describes MODIFY STATISTICS.
	ModifyStatistics = ast.ModifyStatistics

	// ModifyQuery describes MODIFY QUERY.
	ModifyQuery = ast.ModifyQuery

	// ModifyRefresh describes MODIFY REFRESH.
	ModifyRefresh = ast.ModifyRefresh

	// ModifyColumnProperty describes MODIFY COLUMN PROPERTY.
	ModifyColumnProperty = ast.ModifyColumnProperty

	// PartitionAction describes PARTITION ACTION.
	PartitionAction = ast.PartitionAction

	// CreateDictionary declares a ClickHouse lookup dictionary and its source and layout.
	CreateDictionary = ast.CreateDictionary

	// DropDictionary removes the dictionary from a cluster.
	DropDictionary = ast.DropDictionary
)
