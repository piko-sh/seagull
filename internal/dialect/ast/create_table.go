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

// RelationStorage records the storage clauses shared by tables and materialized views.
type RelationStorage struct {
	// EngineSpecific stores dialect-specific storage clauses.
	EngineSpecific map[string]string

	// Comment holds the declared comment.
	Comment string

	// PrimaryKey lists the primary key columns in declaration order.
	PrimaryKey []string
}

// CreateTable declares a table with its columns, inherited and copied relations, or AS
// query.
type CreateTable struct {
	RelationStorage

	// Definition holds the AS query, if present.
	Definition *RawQueryAnalysis

	// PartitionOf names the parent of a table declared as a partition.
	PartitionOf *sqlmodel.TableName

	// Table names the affected table.
	Table sqlmodel.TableName

	// VirtualModuleName names the module that implements a virtual table.
	VirtualModuleName string

	// KeyNames lists explicitly named keys.
	KeyNames []string

	// InheritsTables lists the parent tables in the INHERITS clause.
	InheritsTables []sqlmodel.TableName

	// CopiedTables lists the tables and options from LIKE clauses.
	CopiedTables []CopiedTable

	// Constraints holds the declared table constraints.
	Constraints []sqlmodel.Constraint

	// AttributeNames lists named clauses on column definitions.
	AttributeNames []ColumnClauseName

	// ReadingClauses records which columns each expression or constraint reads.
	ReadingClauses []ReadingClause

	// Columns lists the declared columns in order.
	Columns []sqlmodel.Column

	// IndexScope determines which existing indexes can conflict by name.
	IndexScope IndexNameScope

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool

	// IsWithoutRowID records a WITHOUT ROWID clause.
	IsWithoutRowID bool

	// IsVirtual marks a virtual table declaration.
	IsVirtual bool
}

// NewCreateTable starts a table declaration under its written name.
//
// Takes name (sqlmodel.TableName) which names the object being declared.
//
// Returns *CreateTable which holds the empty table declaration.
func NewCreateTable(name sqlmodel.TableName) *CreateTable {
	return &CreateTable{
		Table:             name,
		RelationStorage:   RelationStorage{},
		Definition:        nil,
		PartitionOf:       nil,
		Columns:           nil,
		Constraints:       nil,
		InheritsTables:    nil,
		CopiedTables:      nil,
		KeyNames:          nil,
		AttributeNames:    nil,
		ReadingClauses:    nil,
		VirtualModuleName: "",
		IndexScope:        IndexNamesInSchema,
		IfNotExists:       false,
		IsWithoutRowID:    false,
		IsVirtual:         false,
	}
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateTable.
func (*CreateTable) schemaKind() MutationKind { return MutationCreateTable }

// CreatedTable returns the CREATE TABLE operation for table-specific parser hooks.
//
// Returns *CreateTable which is nil for a nil change or another operation.
func (change *SchemaChange) CreatedTable() *CreateTable {
	if change == nil {
		return nil
	}
	if table, ok := change.Op.(*CreateTable); ok {
		return table
	}
	return nil
}

// QueryDefinition returns the query supplying a created table or view.
//
// Returns *RawQueryAnalysis which is nil when the operation has no defining query.
func (change *SchemaChange) QueryDefinition() *RawQueryAnalysis {
	switch op := change.Op.(type) {
	case *CreateTable:
		return op.Definition
	case *CreateView:
		return op.Definition
	default:
		return nil
	}
}
