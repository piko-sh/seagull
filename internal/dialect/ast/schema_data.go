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

import "seagull.sh/seagull/internal/sqlmodel"

// KillQuery describes a KILL QUERY command.
type KillQuery struct {
	// Body is the captured SQL following the command or target.
	Body string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationKillQuery.
func (*KillQuery) schemaKind() MutationKind { return MutationKillQuery }

// KillMutation describes a KILL MUTATION command.
type KillMutation struct {
	// Body is the captured SQL following the command or target.
	Body string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationKillMutation.
func (*KillMutation) schemaKind() MutationKind { return MutationKillMutation }

// AsyncDataUpdate describes an asynchronous UPDATE.
type AsyncDataUpdate struct {
	ClusterClause

	// Target is the qualified name written by the statement.
	Target sqlmodel.TableName

	// Body is the captured SQL following the command or target.
	Body string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAsyncDataUpdate.
func (*AsyncDataUpdate) schemaKind() MutationKind { return MutationAsyncDataUpdate }

// AsyncDataDelete describes an asynchronous DELETE.
type AsyncDataDelete struct {
	ClusterClause

	// Target is the qualified name written by the statement.
	Target sqlmodel.TableName

	// Body is the captured SQL following the command or target.
	Body string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAsyncDataDelete.
func (*AsyncDataDelete) schemaKind() MutationKind { return MutationAsyncDataDelete }

// AttachTable describes an ATTACH action.
type AttachTable struct {
	// Target is the qualified name written by the statement.
	Target sqlmodel.TableName

	// Body is the captured SQL following the command or target.
	Body string

	// Object is the TABLE, VIEW, DICTIONARY or DATABASE keyword.
	Object string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAttachTable.
func (*AttachTable) schemaKind() MutationKind { return MutationAttachTable }

// DetachTable describes a DETACH action.
type DetachTable struct {
	// Target is the qualified name written by the statement.
	Target sqlmodel.TableName

	// Body is the captured SQL following the command or target.
	Body string

	// Object is the TABLE, VIEW, DICTIONARY or DATABASE keyword.
	Object string

	// IfExists records the optional DETACH guard.
	IfExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDetachTable.
func (*DetachTable) schemaKind() MutationKind { return MutationDetachTable }
