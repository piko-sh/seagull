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

// AddedTablePart is the named definition read by replay and filled by either an inline
// table declaration or ALTER TABLE.
type AddedTablePart struct {
	AlterTableTarget

	// Name is the projection or skipping-index name.
	Name string

	// Reads lists column names on which the definition depends.
	Reads []string

	// IfNotExists permits a part that already exists.
	IfNotExists bool
}

// DroppedTablePart removes a projection or skipping index.
type DroppedTablePart struct {
	// Name is the named part to remove.
	Name string

	AlterTableTarget

	// IfPartExists permits a missing part.
	IfPartExists bool
}

// MaterializePart identifies the part and optional partition of a MATERIALIZE action.
type MaterializePart struct {
	ClusterClause

	// Table owns the part.
	Table sqlmodel.TableName

	// Name identifies the column, projection or index.
	Name string

	// Partition is the expression following IN PARTITION.
	Partition string
}

// AddProjection describes ADD PROJECTION.
type AddProjection struct {
	// Query is its declared SELECT body.
	Query string

	AddedTablePart
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableAddProjection.
func (*AddProjection) schemaKind() MutationKind { return MutationAlterTableAddProjection }

// AddSkippingIndex describes ADD SKIPPING INDEX.
type AddSkippingIndex struct {
	// Expression is the indexed expression.
	Expression string

	// Type is the index type with any arguments.
	Type string

	// Granularity is the written granularity.
	Granularity string

	AddedTablePart
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableAddSkippingIndex.
func (*AddSkippingIndex) schemaKind() MutationKind { return MutationAlterTableAddSkippingIndex }

// DropProjection describes DROP PROJECTION.
type DropProjection struct {
	DroppedTablePart
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableDropProjection.
func (*DropProjection) schemaKind() MutationKind { return MutationAlterTableDropProjection }

// DropSkippingIndex describes DROP SKIPPING INDEX.
type DropSkippingIndex struct {
	DroppedTablePart
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableDropSkippingIndex.
func (*DropSkippingIndex) schemaKind() MutationKind { return MutationAlterTableDropSkippingIndex }

// MaterializeProjection describes MATERIALIZE PROJECTION.
type MaterializeProjection struct {
	MaterializePart
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableMaterializeProjection.
func (*MaterializeProjection) schemaKind() MutationKind {
	return MutationAlterTableMaterializeProjection
}

// MaterializeIndex describes MATERIALIZE INDEX.
type MaterializeIndex struct {
	MaterializePart
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableMaterializeIndex.
func (*MaterializeIndex) schemaKind() MutationKind { return MutationAlterTableMaterializeIndex }

// MaterializeColumn describes MATERIALIZE COLUMN.
type MaterializeColumn struct {
	MaterializePart
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableMaterializeColumn.
func (*MaterializeColumn) schemaKind() MutationKind { return MutationAlterTableMaterializeColumn }

// MaterializeTTL describes MATERIALIZE TTL.
type MaterializeTTL struct {
	ClusterClause

	// Table is the target table.
	Table sqlmodel.TableName

	// Partition is the optional target partition expression.
	Partition string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableMaterializeColumn.
func (*MaterializeTTL) schemaKind() MutationKind { return MutationAlterTableMaterializeColumn }

// MaterializeStatistics describes MATERIALIZE STATISTICS.
type MaterializeStatistics struct {
	// Table names the affected table.
	Table sqlmodel.TableName

	ClusterClause

	// Partition identifies the partition selected for materialization.
	Partition string

	// Columns lists the columns whose statistics are materialized.
	Columns []string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableMaterializeStatistics.
func (*MaterializeStatistics) schemaKind() MutationKind {
	return MutationAlterTableMaterializeStatistics
}

// AddStatistics describes ADD STATISTICS.
type AddStatistics struct {
	ClusterClause

	// Table names the affected table.
	Table sqlmodel.TableName

	// Columns lists the columns receiving statistics.
	Columns []string

	// Types lists the requested statistic types.
	Types []string

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableAddStatistics.
func (*AddStatistics) schemaKind() MutationKind { return MutationAlterTableAddStatistics }

// DropStatistics describes DROP STATISTICS.
type DropStatistics struct {
	ClusterClause

	// Table names the affected table.
	Table sqlmodel.TableName

	// Columns lists the columns losing statistics.
	Columns []string

	// IfExists records an IF EXISTS clause.
	IfExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableDropStatistics.
func (*DropStatistics) schemaKind() MutationKind { return MutationAlterTableDropStatistics }

// ModifyStatistics describes MODIFY STATISTICS.
type ModifyStatistics struct {
	ClusterClause

	// Table names the affected table.
	Table sqlmodel.TableName

	// Columns lists the columns whose statistics change.
	Columns []string

	// Types lists the requested statistic types.
	Types []string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableModifyStatistics.
func (*ModifyStatistics) schemaKind() MutationKind { return MutationAlterTableModifyStatistics }

// ModifyQuery describes MODIFY QUERY.
type ModifyQuery struct {
	ClusterClause

	// View names the affected view.
	View sqlmodel.TableName

	// Query holds the replacement view query.
	Query string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableModifyQuery.
func (*ModifyQuery) schemaKind() MutationKind { return MutationAlterTableModifyQuery }

// ModifyRefresh describes MODIFY REFRESH.
type ModifyRefresh struct {
	ClusterClause

	// View names the affected view.
	View sqlmodel.TableName

	// Clause holds the replacement refresh clause.
	Clause string

	// Schedule records the refresh schedule.
	Schedule string

	// Interval records the refresh interval.
	Interval string

	// Offset records the refresh offset.
	Offset string

	// After records the delay in an AFTER schedule.
	After string

	// Security records the SQL SECURITY mode.
	Security string

	// Definer names the view's definer.
	Definer string
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableModifyRefresh.
func (*ModifyRefresh) schemaKind() MutationKind { return MutationAlterTableModifyRefresh }

// ModifyColumnProperty describes MODIFY COLUMN PROPERTY.
type ModifyColumnProperty struct {
	ClusterClause

	// Table names the affected table.
	Table sqlmodel.TableName

	// Column names the affected column.
	Column string

	// Clause names the column property to change.
	Clause string

	// Value holds the new property value.
	Value string

	// IfColumnExists skips an absent column on an existing relation.
	IfColumnExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTableModifyColumn.
func (*ModifyColumnProperty) schemaKind() MutationKind { return MutationAlterTableModifyColumn }

// PartitionAction describes PARTITION ACTION.
type PartitionAction struct {
	ClusterClause

	// Table names the affected table.
	Table sqlmodel.TableName

	// Action specifies the change to apply.
	Action string

	// Target identifies a part or partition.
	Target string

	// Expression selects the part or partition to change.
	Expression string

	// Destination identifies the destination of a partition action.
	Destination string

	// Source names the source table.
	Source sqlmodel.TableName

	// Backup holds the backup name from WITH NAME.
	Backup string

	// Detached records the DETACHED modifier.
	Detached bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationAlterTablePartition.
func (*PartitionAction) schemaKind() MutationKind { return MutationAlterTablePartition }

// CreateDictionary declares a ClickHouse lookup dictionary and its source and layout.
type CreateDictionary struct {
	// Dictionary names the dictionary.
	Dictionary sqlmodel.TableName

	// Cluster names the cluster in an ON CLUSTER clause.
	Cluster string

	// Source holds the dictionary's source clause.
	Source string

	// Layout holds the dictionary's layout clause.
	Layout string

	// Lifetime records the dictionary's refresh lifetime.
	Lifetime string

	// Range records the dictionary's range clause.
	Range string

	// Settings records the dictionary's settings.
	Settings string

	// Comment holds the declared comment.
	Comment string

	// Columns lists the declared columns in order.
	Columns []sqlmodel.Column

	// PrimaryKey lists the primary key columns in declaration order.
	PrimaryKey []string

	// IfNotExists records an IF NOT EXISTS clause.
	IfNotExists bool
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationCreateDictionary.
func (*CreateDictionary) schemaKind() MutationKind { return MutationCreateDictionary }

// DropDictionary removes the dictionary from a cluster.
type DropDictionary struct {
	// Dictionary names the dictionary.
	Dictionary sqlmodel.TableName

	// Cluster names the cluster in an ON CLUSTER clause.
	Cluster string

	DropGuard
}

// schemaKind identifies the DDL operation.
//
// Returns MutationKind which is MutationDropDictionary.
func (*DropDictionary) schemaKind() MutationKind { return MutationDropDictionary }
