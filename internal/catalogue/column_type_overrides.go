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

package catalogue

import (
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// unqualifiedColumnParts is the number of parts in a "table.column" reference.
	unqualifiedColumnParts = 2

	// qualifiedColumnParts is the number of parts in a "schema.table.column" reference.
	qualifiedColumnParts = 3
)

// ColumnReference names one column of the catalogue, optionally schema-qualified.
type ColumnReference struct {
	// Schema is the schema name, or empty to search every schema.
	Schema string

	// Table is the table name.
	Table string

	// Column is the column name.
	Column string
}

// partitionKey names a table by the keys of its schema's name and its own, as the
// catalogue's identifier rules compare them.
type partitionKey struct {
	// schema is the key of the table's schema name.
	schema string

	// name is the key of the table's name.
	name string
}

// partitionIndex maps each partitioned table, by its key, to the tables that partition it
// directly, as their PartitionOf names it.
type partitionIndex map[partitionKey][]*sqlmodel.Table

// newPartitionIndex indexes the tables of a catalogue that partition another by the table
// their PartitionOf names.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the tables.
//
// Returns partitionIndex which maps each partitioned table's key to its partitions.
func newPartitionIndex(catalogue *sqlmodel.Catalogue) partitionIndex {
	index := make(partitionIndex)
	for _, schema := range catalogue.Schemas {
		if schema == nil {
			continue
		}
		for _, table := range schema.Tables {
			if table == nil || table.PartitionOf == nil {
				continue
			}
			key := partitionKey{schema: catalogue.Key(table.PartitionOf.Schema), name: catalogue.Key(table.PartitionOf.Name)}
			index[key] = append(index[key], table)
		}
	}
	return index
}

// ParseColumnReference splits a "table.column" or "schema.table.column" reference.
//
// Takes reference (string) which is the reference as configured.
//
// Returns ColumnReference which holds the parts.
// Returns error which wraps fault.ErrInvalidConfig when the reference does not have two
// or three non-empty dot-separated parts.
func ParseColumnReference(reference string) (ColumnReference, error) {
	parts := strings.Split(reference, ".")
	if slices.Contains(parts, "") || (len(parts) != unqualifiedColumnParts && len(parts) != qualifiedColumnParts) {
		return ColumnReference{}, fmt.Errorf("column %q must be table.column or schema.table.column: %w",
			reference, fault.ErrInvalidConfig)
	}
	if len(parts) == unqualifiedColumnParts {
		return ColumnReference{Schema: "", Table: parts[0], Column: parts[1]}, nil
	}
	return ColumnReference{Schema: parts[0], Table: parts[1], Column: parts[2]}, nil
}

// ApplyColumnTypeOverrides attaches declared column settings to their catalogue columns
// and partitions. A directive on the column takes precedence over configuration.
//
// Takes catalogue (*sqlmodel.Catalogue) which owns the columns.
// Takes overrides ([]sqlmodel.ColumnOverride) which names the configured columns.
//
// Returns []diag.SourceError which reports Q037 when a named column is missing.
func ApplyColumnTypeOverrides(catalogue *sqlmodel.Catalogue, overrides []sqlmodel.ColumnOverride) []diag.SourceError {
	names := make([]string, len(overrides))
	for index := range overrides {
		names[index] = overrides[index].Column
	}
	missing := ColumnTargets(catalogue, names, func(index int, column *sqlmodel.Column) {
		applyColumnTypeOverride(column, overrides[index])
	})
	if len(missing) == 0 {
		return nil
	}
	known := collectKnownTableColumns(catalogue, writtenAsNamed)
	var diagnostics []diag.SourceError
	for _, index := range missing {
		diagnostics = append(diagnostics, diagbuild.NewErrorBuilder("").UnknownOverrideMigrationColumn(
			diagbuild.TextSpan{}, "type override", names[index], known))
	}
	return diagnostics
}

// ColumnTargets resolves configured column names, including their inherited partitions.
// Names a separate configuration check reports as unknown have no targets.
//
// Takes catalogue (*sqlmodel.Catalogue) which is searched.
// Takes names ([]string) which lists configured column references in order.
// Takes visit (func(int, *sqlmodel.Column)) which receives the index in names and a
// target.
//
// Returns []int which holds the positions of missing column names.
func ColumnTargets(catalogue *sqlmodel.Catalogue, names []string, visit func(int, *sqlmodel.Column)) []int {
	var missing []int
	var partitions partitionIndex
	for index, name := range names {
		if name == "" {
			continue
		}
		reference, err := ParseColumnReference(name)
		column := findReferencedColumn(catalogue, reference)
		if err != nil || column == nil {
			missing = append(missing, index)
			continue
		}
		visit(index, column)
		if partitions == nil {
			partitions = newPartitionIndex(catalogue)
		}
		for _, child := range partitionColumns(catalogue, reference, partitions) {
			visit(index, child)
		}
	}
	return missing
}

// partitionColumns returns the column a reference names in every partition, at every
// level, of the table it names, since a partition holds its parent's columns. Each table
// is visited once, so partitions that name each other in a cycle end the walk.
//
// Takes catalogue (*sqlmodel.Catalogue) which holds the tables.
// Takes reference (ColumnReference) which names a table's column.
// Takes partitions (partitionIndex) which maps each table to its partitions.
//
// Returns []*sqlmodel.Column which aliases the partitions' columns.
func partitionColumns(catalogue *sqlmodel.Catalogue, reference ColumnReference, partitions partitionIndex) []*sqlmodel.Column {
	identifiers := catalogue.Identifiers
	parent := catalogue.LookupTable(identifiers.Fold(reference.Schema, false), identifiers.Fold(reference.Table, false))
	if parent == nil {
		return nil
	}
	columnName := identifiers.Fold(reference.Column, false)
	var columns []*sqlmodel.Column
	visited := map[*sqlmodel.Table]struct{}{parent: {}}
	for pending := []*sqlmodel.Table{parent}; len(pending) > 0; pending = pending[1:] {
		current := pending[0]
		for _, partition := range partitions[partitionKey{schema: catalogue.Key(current.Schema), name: catalogue.Key(current.Name)}] {
			if _, seen := visited[partition]; seen {
				continue
			}
			visited[partition] = struct{}{}
			pending = append(pending, partition)
			for index := range partition.Columns {
				if identifiers.Equal(partition.Columns[index].Name, columnName) {
					columns = append(columns, &partition.Columns[index])
				}
			}
		}
	}
	return columns
}

// applyColumnTypeOverride sets a column's configured Go type and element nullability
// unless a directive already supplied the corresponding setting.
//
// Takes column (*sqlmodel.Column) which receives the override.
// Takes override (sqlmodel.ColumnOverride) which is the configured override.
func applyColumnTypeOverride(column *sqlmodel.Column, override sqlmodel.ColumnOverride) {
	if column.Declaration == nil {
		column.Declaration = override.Declaration
	}
	if override.NonNullElements != nil && column.NonNullElements == nil {
		column.NonNullElements = new(*override.NonNullElements)
	}
}

// findReferencedColumn finds the column a reference names, in the schema it names, or,
// without a schema, in the first schema on the search path that holds the table.
//
// Takes catalogue (*sqlmodel.Catalogue) which is searched.
// Takes reference (ColumnReference) which names the column.
//
// Returns *sqlmodel.Column which aliases the catalogue's column, or nil when there is
// none.
func findReferencedColumn(catalogue *sqlmodel.Catalogue, reference ColumnReference) *sqlmodel.Column {
	if catalogue == nil || reference.Table == "" {
		return nil
	}
	identifiers := catalogue.Identifiers
	return catalogue.FindColumn(
		identifiers.Fold(reference.Schema, false),
		identifiers.Fold(reference.Table, false),
		identifiers.Fold(reference.Column, false),
	)
}

// writtenAsNamed writes a name as the catalogue holds it, as a configured column
// override's suggestion shows it.
//
// Takes name (string) which is the name.
//
// Returns string which is the name unchanged.
func writtenAsNamed(name string) string {
	return name
}
