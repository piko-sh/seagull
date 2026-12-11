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
)
