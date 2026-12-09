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
	// AccessClause holds the common syntax of a user, role, policy, quota or profile action.
	AccessClause = ast.AccessClause

	// AccessOperation is one of the statements that acts on a named access-control object.
	AccessOperation = ast.AccessOperation

	// CreateUser describes CREATE USER.
	CreateUser = ast.CreateUser

	// AlterUser describes ALTER USER.
	AlterUser = ast.AlterUser

	// DropUser describes DROP USER.
	DropUser = ast.DropUser

	// CreateRole describes CREATE ROLE.
	CreateRole = ast.CreateRole

	// AlterRole describes ALTER ROLE.
	AlterRole = ast.AlterRole

	// DropRole describes DROP ROLE.
	DropRole = ast.DropRole

	// CreatePolicy describes CREATE POLICY.
	CreatePolicy = ast.CreatePolicy

	// AlterPolicy describes ALTER POLICY.
	AlterPolicy = ast.AlterPolicy

	// DropPolicy describes DROP POLICY.
	DropPolicy = ast.DropPolicy

	// CreateQuota describes CREATE QUOTA.
	CreateQuota = ast.CreateQuota

	// AlterQuota describes ALTER QUOTA.
	AlterQuota = ast.AlterQuota

	// DropQuota describes DROP QUOTA.
	DropQuota = ast.DropQuota

	// CreateSettingsProfile describes CREATE SETTINGS PROFILE.
	CreateSettingsProfile = ast.CreateSettingsProfile

	// AlterSettingsProfile describes ALTER SETTINGS PROFILE.
	AlterSettingsProfile = ast.AlterSettingsProfile

	// DropSettingsProfile describes DROP SETTINGS PROFILE.
	DropSettingsProfile = ast.DropSettingsProfile

	// Grant describes a GRANT command.
	Grant = ast.Grant

	// Revoke describes a REVOKE command.
	Revoke = ast.Revoke

	// Backup describes a BACKUP command.
	Backup = ast.Backup

	// Restore describes a RESTORE command.
	Restore = ast.Restore

	// AddedTablePart is the named definition read by replay and filled by either an inline
	// table declaration or ALTER TABLE.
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
