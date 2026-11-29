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

package sqlite

import (
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// moduleFTS5 is the module name of an FTS5 full-text virtual table.
	moduleFTS5 = "fts5"

	// seriesFunction is the table function of SQLite's series extension, which neither
	// driver's build includes, so the parser warns of a query reading it.
	seriesFunction = "generate_series"
)

// staticColumnKind identifies one of the visible column types of SQLite's built-in
// table-valued sources.
type staticColumnKind uint8

const (
	// requiredInteger is a NOT NULL integer column.
	requiredInteger staticColumnKind = iota

	// requiredText is a NOT NULL text column.
	requiredText

	// nullableInteger is a nullable integer column.
	nullableInteger

	// nullableText is a nullable text column.
	nullableText

	// staticColumnKindCount is the number of column kinds, sizing the template array.
	staticColumnKindCount
)

// staticColumn describes a column of a fixed result before its package-level expansion.
type staticColumn struct {
	// name is the column's name.
	name string

	// kind selects the column's type and nullability template.
	kind staticColumnKind
}

// staticResult lists the columns of a built-in source in SQLite's result order.
type staticResult []staticColumn

// staticSource associates a built-in source's lookup name with its result.
type staticSource struct {
	// name is the source's lookup name.
	name string

	// columns is the source's result shape.
	columns staticResult
}

var (
	// staticColumnTypes holds the complete SQLite result types and their nullability.
	staticColumnTypes = staticResultTypes()

	// jsonTableColumns describes the output schema shared by SQLite's json_each and
	// json_tree table-valued functions.
	jsonTableColumns = staticResult{
		{name: "key", kind: nullableText}, {name: "value", kind: nullableText}, {name: "type", kind: nullableText}, {name: "atom", kind: nullableText},
		{name: "id", kind: nullableInteger}, {name: "parent", kind: nullableInteger}, {name: "fullkey", kind: nullableText}, {name: "path", kind: nullableText},
	}.columns()

	// schemaTableShape describes the schema table SQLite keeps for each database.
	schemaTableShape = staticResult{
		{name: "type", kind: requiredText}, {name: "name", kind: requiredText}, {name: "tbl_name", kind: requiredText},
		{name: "rootpage", kind: requiredInteger}, {name: "sql", kind: nullableText},
	}.columns()

	// schemaTableColumns maps the names SQLite gives its schema tables, for the main and
	// temporary databases and under their legacy names, to their columns. No migration
	// creates them, so the analyser reads them as built-in table-valued sources.
	schemaTableColumns = map[string][]ast.ScopedColumn{
		"sqlite_schema":      schemaTableShape,
		"sqlite_master":      schemaTableShape,
		"sqlite_temp_schema": schemaTableShape,
		"sqlite_temp_master": schemaTableShape,
	}

	// pragmaFunctionColumns maps SQLite's pragma table-valued functions, such as
	// pragma_table_info, to their visible columns.
	pragmaFunctionColumns = staticSourceColumns([]staticSource{
		{name: "pragma_table_info", columns: staticResult{
			{name: "cid", kind: requiredInteger}, {name: "name", kind: requiredText}, {name: "type", kind: requiredText},
			{name: "notnull", kind: requiredInteger}, {name: "dflt_value", kind: nullableText}, {name: "pk", kind: requiredInteger},
		}},
		{name: "pragma_table_xinfo", columns: staticResult{
			{name: "cid", kind: requiredInteger}, {name: "name", kind: requiredText}, {name: "type", kind: requiredText},
			{name: "notnull", kind: requiredInteger}, {name: "dflt_value", kind: nullableText}, {name: "pk", kind: requiredInteger},
			{name: "hidden", kind: requiredInteger},
		}},
		{name: "pragma_table_list", columns: staticResult{
			{name: "schema", kind: requiredText}, {name: "name", kind: requiredText}, {name: "type", kind: requiredText},
			{name: "ncol", kind: requiredInteger}, {name: "wr", kind: requiredInteger}, {name: "strict", kind: requiredInteger},
		}},
		{name: "pragma_index_list", columns: staticResult{
			{name: "seq", kind: requiredInteger}, {name: "name", kind: requiredText}, {name: "unique", kind: requiredInteger},
			{name: "origin", kind: requiredText}, {name: "partial", kind: requiredInteger},
		}},
		{name: "pragma_index_info", columns: staticResult{
			{name: "seqno", kind: requiredInteger}, {name: "cid", kind: requiredInteger}, {name: "name", kind: nullableText},
		}},
		{name: "pragma_index_xinfo", columns: staticResult{
			{name: "seqno", kind: requiredInteger}, {name: "cid", kind: requiredInteger}, {name: "name", kind: nullableText},
			{name: "desc", kind: requiredInteger}, {name: "coll", kind: nullableText}, {name: "key", kind: requiredInteger},
		}},
		{name: "pragma_foreign_key_list", columns: staticResult{
			{name: "id", kind: requiredInteger}, {name: "seq", kind: requiredInteger}, {name: "table", kind: requiredText},
			{name: "from", kind: requiredText}, {name: "to", kind: nullableText}, {name: "on_update", kind: requiredText},
			{name: "on_delete", kind: requiredText}, {name: "match", kind: requiredText},
		}},
		{name: "pragma_foreign_key_check", columns: staticResult{
			{name: "table", kind: requiredText}, {name: "rowid", kind: nullableInteger}, {name: "parent", kind: requiredText},
			{name: "fkid", kind: requiredInteger},
		}},
		{name: "pragma_database_list", columns: staticResult{
			{name: "seq", kind: requiredInteger}, {name: "name", kind: requiredText}, {name: "file", kind: requiredText},
		}},
		{name: "pragma_collation_list", columns: staticResult{{name: "seq", kind: requiredInteger}, {name: "name", kind: requiredText}}},
		{name: "pragma_module_list", columns: staticResult{{name: "name", kind: requiredText}}},
		{name: "pragma_pragma_list", columns: staticResult{{name: "name", kind: requiredText}}},
		{name: "pragma_compile_options", columns: staticResult{{name: "compile_options", kind: requiredText}}},
		{name: "pragma_function_list", columns: staticResult{
			{name: "name", kind: requiredText}, {name: "builtin", kind: requiredInteger}, {name: "type", kind: requiredText},
			{name: "enc", kind: requiredText}, {name: "narg", kind: requiredInteger}, {name: "flags", kind: requiredInteger},
		}},
		{name: "pragma_integrity_check", columns: staticResult{{name: "integrity_check", kind: requiredText}}},
		{name: "pragma_quick_check", columns: staticResult{{name: "quick_check", kind: requiredText}}},
		{name: "pragma_user_version", columns: staticResult{{name: "user_version", kind: requiredInteger}}},
		{name: "pragma_application_id", columns: staticResult{{name: "application_id", kind: requiredInteger}}},
		{name: "pragma_schema_version", columns: staticResult{{name: "schema_version", kind: requiredInteger}}},
		{name: "pragma_page_count", columns: staticResult{{name: "page_count", kind: requiredInteger}}},
		{name: "pragma_page_size", columns: staticResult{{name: "page_size", kind: requiredInteger}}},
		{name: "pragma_freelist_count", columns: staticResult{{name: "freelist_count", kind: requiredInteger}}},
		{name: "pragma_foreign_keys", columns: staticResult{{name: "foreign_keys", kind: requiredInteger}}},
		{name: "pragma_journal_mode", columns: staticResult{{name: "journal_mode", kind: requiredText}}},
		{name: "pragma_encoding", columns: staticResult{{name: "encoding", kind: requiredText}}},
	}, 0)

	// tableValuedFunctionColumns maps SQLite table-valued function names, and the built-in
	// sources the analyser reads as table-valued, to their output column schemas.
	tableValuedFunctionColumns = mergedTableValuedFunctionColumns(map[string][]ast.ScopedColumn{
		"json_each":    jsonTableColumns,
		"json_tree":    jsonTableColumns,
		seriesFunction: staticResult{{name: "value", kind: requiredInteger}}.columns(),
	}, schemaTableColumns, pragmaFunctionColumns)
)

// mergedTableValuedFunctionColumns combines the table-valued function schemas into one
// lookup.
//
// Takes groups (...map[string][]ast.ScopedColumn) which are the schemas to combine.
//
// Returns map[string][]ast.ScopedColumn which holds every entry of every group.
func mergedTableValuedFunctionColumns(groups ...map[string][]ast.ScopedColumn) map[string][]ast.ScopedColumn {
	merged := make(map[string][]ast.ScopedColumn)
	for _, group := range groups {
		maps.Copy(merged, group)
	}
	return merged
}

// isBuiltinRelation reports whether a FROM source names one of SQLite's built-in
// relations that may be written without call parentheses, such as a schema table like
// sqlite_schema, or an argument-less pragma function such as pragma_table_list.
//
// Takes name (string) which is the source's name.
//
// Returns bool which is true for a built-in relation.
func isBuiltinRelation(name string) bool {
	lowered := strings.ToLower(name)
	if _, known := schemaTableColumns[lowered]; known {
		return true
	}
	_, known := pragmaFunctionColumns[lowered]
	return known
}

// staticResultTypes normalises each affinity once before the built-in shapes are
// expanded.
//
// Returns [staticColumnKindCount]ast.ScopedColumn which holds the unnamed column template
// for each kind.
func staticResultTypes() [staticColumnKindCount]ast.ScopedColumn {
	integer := tvfSQLType("integer", sqlmodel.TypeCategoryInteger)
	text := tvfSQLType("text", sqlmodel.TypeCategoryText)
	return [staticColumnKindCount]ast.ScopedColumn{
		requiredInteger: {Origin: sqlmodel.ColumnOrigin{}, Name: "", SQLType: integer, Nullable: false},
		requiredText:    {Origin: sqlmodel.ColumnOrigin{}, Name: "", SQLType: text, Nullable: false},
		nullableInteger: {Origin: sqlmodel.ColumnOrigin{}, Name: "", SQLType: integer, Nullable: true},
		nullableText:    {Origin: sqlmodel.ColumnOrigin{}, Name: "", SQLType: text, Nullable: true},
	}
}

// columns expands a standalone static result once during package initialisation.
//
// Returns []ast.ScopedColumn which holds the named, typed columns in result order.
func (shape staticResult) columns() []ast.ScopedColumn {
	columns := make([]ast.ScopedColumn, len(shape))
	shape.fill(columns)
	return columns
}

// fill copies type and nullability from the shared templates into a result's storage.
//
// Takes columns ([]ast.ScopedColumn) which receives one column per shape entry and must
// be at least as long as the shape.
func (shape staticResult) fill(columns []ast.ScopedColumn) {
	for i, column := range shape {
		columns[i] = staticColumnTypes[column.kind]
		columns[i].Name = column.name
	}
}

// staticSourceColumns expands a group of result shapes into one backing array at startup.
//
// Each source's columns occupy a distinct, capacity-limited slice. The map reserves room
// for additional names the caller registers.
//
// Takes sources ([]staticSource) which are the sources to expand.
// Takes additional (int) which is the number of extra map entries to reserve.
//
// Returns map[string][]ast.ScopedColumn which maps each source's name to its columns.
func staticSourceColumns(sources []staticSource, additional int) map[string][]ast.ScopedColumn {
	total := 0
	for _, source := range sources {
		total += len(source.columns)
	}
	storage := make([]ast.ScopedColumn, total)
	results := make(map[string][]ast.ScopedColumn, len(sources)+additional)
	for _, source := range sources {
		size := len(source.columns)
		columns := storage[:size:size]
		source.columns.fill(columns)
		results[source.name] = columns
		storage = storage[size:]
	}
	return results
}

// fullTextTableNames collects the lower-cased names of the catalogue's FTS5 tables.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the schema a query runs against, or nil.
//
// Returns map[string]bool which holds one entry per FTS5 table, or nil when there are
// none.
func fullTextTableNames(catalogue *sqlmodel.Catalogue) map[string]bool {
	if catalogue == nil {
		return nil
	}
	var names map[string]bool
	for _, schema := range catalogue.Schemas {
		if schema == nil {
			continue
		}
		for name, table := range schema.Tables {
			if table == nil || !strings.EqualFold(table.VirtualModuleName, moduleFTS5) {
				continue
			}
			if names == nil {
				names = make(map[string]bool)
			}
			names[strings.ToLower(name)] = true
		}
	}
	return names
}

// fullTextTableColumns returns the columns the table-valued form of an FTS5 table,
// `docs('query')`, produces. They are the table's declared columns without the hidden
// ones.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the schema to look the table up in.
// Takes functionName (string) which is the table-valued function name.
//
// Returns []ast.ScopedColumn which holds the columns, or nil when functionName is not an
// FTS5 table.
func fullTextTableColumns(catalogue *sqlmodel.Catalogue, functionName string) []ast.ScopedColumn {
	table := findFullTextTable(catalogue, functionName)
	if table == nil {
		return nil
	}
	columns := make([]ast.ScopedColumn, 0, len(table.Columns))
	for index := range table.Columns {
		if table.Columns[index].Hidden {
			continue
		}
		columns = append(columns, ast.ScopedColumn{Origin: sqlmodel.ColumnOrigin{},
			Name:     table.Columns[index].Name,
			SQLType:  table.Columns[index].SQLType,
			Nullable: table.Columns[index].Nullable,
		})
	}
	return columns
}

// findFullTextTable finds the FTS5 table of the given name, searching the schemas in name
// order so the result is stable.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the schema to look the table up in, or
// nil.
// Takes name (string) which is the table name, matched ignoring case.
//
// Returns *sqlmodel.Table which is the FTS5 table, or nil when there is none.
func findFullTextTable(catalogue *sqlmodel.Catalogue, name string) *sqlmodel.Table {
	if catalogue == nil {
		return nil
	}
	for _, schemaName := range slices.Sorted(maps.Keys(catalogue.Schemas)) {
		schema := catalogue.Schemas[schemaName]
		if schema == nil {
			continue
		}
		for tableName, table := range schema.Tables {
			if table != nil && strings.EqualFold(tableName, name) && strings.EqualFold(table.VirtualModuleName, moduleFTS5) {
				return table
			}
		}
	}
	return nil
}

// tvfSQLType constructs a SQLType for a table-valued function column.
//
// Takes engineName (string) which is the SQLite affinity name.
// Takes category (sqlmodel.SQLTypeCategory) which is the categorised type.
//
// Returns sqlmodel.SQLType which is the normalised type of the name when it falls in the
// category, carrying its structural attributes, and otherwise the bare category and name.
func tvfSQLType(engineName string, category sqlmodel.SQLTypeCategory) sqlmodel.SQLType {
	if normalised := normaliseTypeName(engineName); normalised.Category == category {
		return normalised
	}
	return sqlmodel.NewSQLType(category, engineName)
}
