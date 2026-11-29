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

package clickhouse

import (
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// engineClausePartitionBy is the EngineSpecific key for the PARTITION BY clause.
	engineClausePartitionBy = "PARTITION_BY"

	// partitionValueColumn is the virtual column holding a MergeTree row's partition key
	// values, which only a table with a partition key has.
	partitionValueColumn = "_partition_value"

	// tupleFunctionOpening opens a partition key written as tuple(...).
	tupleFunctionOpening = "tuple("
)

// virtualColumn is a column a table engine gives a table without the table declaring it,
// with its type as DESCRIBE TABLE reports it under describe_include_virtual_columns.
type virtualColumn struct {
	// name is the column's name.
	name string

	// typeText is the column's type as ClickHouse writes it.
	typeText string
}

var (
	// tableNameColumns are the virtual columns naming a row's table and database.
	tableNameColumns = []virtualColumn{
		{name: "_table", typeText: "LowCardinality(String)"},
		{name: "_database", typeText: "LowCardinality(String)"},
	}

	// mergeTreeColumns are the virtual columns ClickHouse 26.8 gives a MergeTree-family
	// table besides _partition_value.
	mergeTreeColumns = append([]virtualColumn{
		{name: "_part", typeText: "LowCardinality(String)"},
		{name: "_part_index", typeText: "UInt64"},
		{name: "_part_starting_offset", typeText: "UInt64"},
		{name: "_part_uuid", typeText: "UUID"},
		{name: "_partition_id", typeText: "LowCardinality(String)"},
		{name: "_sample_factor", typeText: "Float64"},
		{name: "_part_offset", typeText: "UInt64"},
		{name: "_part_granule_offset", typeText: "UInt64"},
		{name: "_part_data_version", typeText: "UInt64"},
		{name: "_disk_name", typeText: "LowCardinality(String)"},
		{name: "_row_exists", typeText: "UInt8"},
		{name: "_block_number", typeText: "UInt64"},
		{name: "_block_offset", typeText: "UInt64"},
	}, tableNameColumns...)

	// fileColumns are the virtual columns ClickHouse 26.8 gives a table that reads files, as
	// the File, URL and S3 engines do.
	fileColumns = []virtualColumn{
		{name: "_path", typeText: "LowCardinality(String)"},
		{name: "_file", typeText: "LowCardinality(String)"},
		{name: "_size", typeText: "Nullable(UInt64)"},
		{name: "_time", typeText: "Nullable(DateTime)"},
		{name: "_table", typeText: "LowCardinality(String)"},
	}

	// distributedColumns are the virtual columns a Distributed table has of its own. Those
	// of the tables it reads are not modelled.
	distributedColumns = append([]virtualColumn{{name: "_shard_num", typeText: "UInt32"}}, tableNameColumns...)

	// engineVirtualColumns maps a lower-cased table engine name to its virtual columns. An
	// engine not listed, or one of the MergeTree family, which mergeTreeColumns covers, is
	// given none, as Null and Set have none.
	engineVirtualColumns = map[string][]virtualColumn{
		"memory":         tableNameColumns,
		"log":            tableNameColumns,
		"tinylog":        tableNameColumns,
		"stripelog":      tableNameColumns,
		"join":           tableNameColumns,
		"generaterandom": tableNameColumns,
		"merge":          tableNameColumns,
		"buffer":         tableNameColumns[:1],
		"distributed":    distributedColumns,
		"file":           fileColumns,
		"url":            fileColumns,
		"s3":             fileColumns,
	}
)

// addVirtualColumns adds the virtual columns of a created table's engine as hidden typed
// columns, which a query may name but SELECT * leaves out and an INSERT cannot write.
//
// A table without an ENGINE clause is a MergeTree table, as ClickHouse makes it. A table
// copied from another without one keeps the columns it copies. A virtual column whose
// name a declared column takes is left out, as the declared column hides it.
//
// Takes mutation (*ast.CreateTable) which is the CREATE TABLE.
func (p *parser) addVirtualColumns(mutation *ast.CreateTable) {
	engineText, declared := mutation.EngineSpecific[engineClauseEngine]
	if !declared && len(mutation.CopiedTables) > 0 {
		return
	}
	name, _ := splitEngineNameAndArgs(strings.TrimLeft(engineText, "= "))
	lowered := strings.ToLower(name)
	columns := engineVirtualColumns[lowered]
	mergeTree := !declared || strings.HasSuffix(lowered, "mergetree")
	if mergeTree {
		columns = mergeTreeColumns
	}
	taken := make(map[string]bool, len(mutation.Columns))
	for index := range mutation.Columns {
		taken[mutation.Columns[index].Name] = true
	}
	for _, virtual := range columns {
		if taken[virtual.name] {
			continue
		}
		parsed, err := p.types.parse(virtual.typeText)
		if err != nil {
			continue
		}
		mutation.Columns = append(mutation.Columns, hiddenColumn(virtual.name, parsed.SQLType, parsed.Nullable))
	}
	partition, partitioned := mutation.EngineSpecific[engineClausePartitionBy]
	if mergeTree && partitioned && !taken[partitionValueColumn] {
		if sqlType, keyed := partitionValueType(partition, mutation.Columns); keyed {
			mutation.Columns = append(mutation.Columns, hiddenColumn(partitionValueColumn, sqlType, false))
		}
	}
}

// hiddenColumn returns a virtual column as the catalogue holds one, hidden from SELECT *
// and generated by the engine, so an INSERT cannot write it.
//
// Takes name (string) which is the column's name.
// Takes sqlType (sqlmodel.SQLType) which is its type.
// Takes nullable (bool) which reports whether it may be NULL.
//
// Returns sqlmodel.Column which is the column.
func hiddenColumn(name string, sqlType sqlmodel.SQLType, nullable bool) sqlmodel.Column {
	column := sqlmodel.NewColumn(name, sqlType, nullable)
	column.Hidden = true
	column.IsGenerated = true
	column.GeneratedKind = sqlmodel.GeneratedKindEngine
	return column
}

// partitionValueType infers the tuple type of _partition_value from plain partition key
// columns.
//
// Other key expressions leave the type unknown.
//
// Takes partition (string) which is the PARTITION BY expression as captured.
// Takes columns ([]sqlmodel.Column) which are the table's columns.
//
// Returns sqlmodel.SQLType which is the tuple's type.
// Returns bool which is false when the key is empty, as tuple() is, and the table has no
// partitions.
func partitionValueType(partition string, columns []sqlmodel.Column) (sqlmodel.SQLType, bool) {
	key := strings.TrimSpace(partition)
	lowered := strings.ToLower(key)
	switch {
	case strings.HasPrefix(lowered, tupleFunctionOpening) && strings.HasSuffix(key, ")"):
		key = key[len(tupleFunctionOpening) : len(key)-1]
	case strings.HasPrefix(key, "(") && strings.HasSuffix(key, ")"):
		key = key[1 : len(key)-1]
	}
	if strings.TrimSpace(key) == "" {
		return sqlmodel.SQLType{}, false
	}
	elements := splitTopLevelArguments(key)
	fields := make([]sqlmodel.StructField, 0, len(elements))
	for index, element := range elements {
		column := keyColumn(strings.Trim(strings.TrimSpace(element), "`"), columns)
		if column == nil {
			return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), true
		}
		elementType := column.SQLType
		elementType.Nullable = elementType.Nullable || column.Nullable
		fields = append(fields, sqlmodel.StructField{Name: synthesiseAnonymousFieldName(index + 1), SQLType: elementType, Positional: true})
	}
	return tupleOf(fields), true
}

// keyColumn finds the stored column a partition key element names.
//
// Takes name (string) which is the element.
// Takes columns ([]sqlmodel.Column) which are the table's columns.
//
// Returns *sqlmodel.Column which is the column, or nil when the element names none.
func keyColumn(name string, columns []sqlmodel.Column) *sqlmodel.Column {
	for index := range columns {
		if columns[index].Name == name && !columns[index].Hidden {
			return &columns[index]
		}
	}
	return nil
}
