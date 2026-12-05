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

package ast

// AccessClause holds the common syntax of a user, role, policy, quota or profile action.
type AccessClause struct {
	// Name is the access object's name.
	Name string

	// Cluster is the optional ON CLUSTER target.
	Cluster string

	// Body is the remaining access definition or modification.
	Body string

	// IfExists records the optional guard on an ALTER or DROP.
	IfExists bool
}

// AccessObject returns the clause a dialect fills from its access-control grammar.
//
// Returns *AccessClause which points to the operation's access clause.
func (clause *AccessClause) AccessObject() *AccessClause { return clause }

// AccessOperation is one of the statements that acts on a named access-control object.
type AccessOperation interface {
	SchemaOp

	// AccessObject returns the access-control operands.
	//
	// Returns *AccessClause which points to the operation's access clause.
	AccessObject() *AccessClause
}

// CreateUser describes CREATE USER.
type CreateUser struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateUser.
func (*CreateUser) schemaKind() MutationKind { return MutationCreateUser }

// AlterUser describes ALTER USER.
type AlterUser struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterUser.
func (*AlterUser) schemaKind() MutationKind { return MutationAlterUser }

// DropUser describes DROP USER.
type DropUser struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropUser.
func (*DropUser) schemaKind() MutationKind { return MutationDropUser }

// CreateRole describes CREATE ROLE.
type CreateRole struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateRole.
func (*CreateRole) schemaKind() MutationKind { return MutationCreateRole }

// AlterRole describes ALTER ROLE.
type AlterRole struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterRole.
func (*AlterRole) schemaKind() MutationKind { return MutationAlterRole }

// DropRole describes DROP ROLE.
type DropRole struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropRole.
func (*DropRole) schemaKind() MutationKind { return MutationDropRole }

// CreatePolicy describes CREATE POLICY.
type CreatePolicy struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreatePolicy.
func (*CreatePolicy) schemaKind() MutationKind { return MutationCreatePolicy }

// AlterPolicy describes ALTER POLICY.
type AlterPolicy struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterPolicy.
func (*AlterPolicy) schemaKind() MutationKind { return MutationAlterPolicy }

// DropPolicy describes DROP POLICY.
type DropPolicy struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropPolicy.
func (*DropPolicy) schemaKind() MutationKind { return MutationDropPolicy }

// CreateQuota describes CREATE QUOTA.
type CreateQuota struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateQuota.
func (*CreateQuota) schemaKind() MutationKind { return MutationCreateQuota }

// AlterQuota describes ALTER QUOTA.
type AlterQuota struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterQuota.
func (*AlterQuota) schemaKind() MutationKind { return MutationAlterQuota }

// DropQuota describes DROP QUOTA.
type DropQuota struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropQuota.
func (*DropQuota) schemaKind() MutationKind { return MutationDropQuota }

// CreateSettingsProfile describes CREATE SETTINGS PROFILE.
type CreateSettingsProfile struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateSettingsProfile.
func (*CreateSettingsProfile) schemaKind() MutationKind { return MutationCreateSettingsProfile }

// AlterSettingsProfile describes ALTER SETTINGS PROFILE.
type AlterSettingsProfile struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterSettingsProfile.
func (*AlterSettingsProfile) schemaKind() MutationKind { return MutationAlterSettingsProfile }

// DropSettingsProfile describes DROP SETTINGS PROFILE.
type DropSettingsProfile struct{ AccessClause }

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropSettingsProfile.
func (*DropSettingsProfile) schemaKind() MutationKind { return MutationDropSettingsProfile }

// Grant describes a GRANT command.
type Grant struct {
	// Body is the captured SQL following the command or target.
	Body string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationGrantManagement.
func (*Grant) schemaKind() MutationKind { return MutationGrantManagement }

// Revoke describes a REVOKE command.
type Revoke struct {
	// Body is the captured SQL following the command or target.
	Body string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationGrantManagement.
func (*Revoke) schemaKind() MutationKind { return MutationGrantManagement }

// Backup describes a BACKUP command.
type Backup struct {
	// Body is the captured SQL following the command or target.
	Body string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationBackup.
func (*Backup) schemaKind() MutationKind { return MutationBackup }

// Restore describes a RESTORE command.
type Restore struct {
	// Body is the captured SQL following the command or target.
	Body string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationRestore.
func (*Restore) schemaKind() MutationKind { return MutationRestore }
