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

package sqlmodel

// AnalysedQuery is the fully resolved result of query analysis, with all types and
// nullability propagated.
type AnalysedQuery struct {
	// Filename is the source SQL file path.
	Filename string

	// SQL is the original SQL text.
	SQL string

	// Name is the query name from the sgl.query directive.
	Name string

	// RowType is the name the query header's row: keyword gives the struct the query's rows
	// are read into, as written, which every query giving the same name shares, or empty
	// when the header gives none.
	RowType string

	// Description is the query's description, made of the prose comment lines of its header,
	// above or among its directive lines and before its SQL, without their comment markers,
	// one line per comment line and an empty line between paragraphs. It is empty when the
	// header holds no prose.
	Description string

	// GroupedProjection is an alternative that keeps native grouping and ordering inside a
	// derived table when a driver needs to convert a grouping alias for scanning.
	GroupedProjection *GroupedProjection `json:",omitempty"`

	// CountTemplate is the SQL that counts the rows the query returns, for the runtime
	// builder's Count terminal, as segments with its own argument order. It is nil when
	// counting does not apply to the query.
	CountTemplate *SQLTemplate

	// FilteredTemplate is the SQL a runtime builder runs once Where added a condition, for a
	// query whose select list aggregates, holds a window function or returns a set.
	//
	// It wraps the statement as written in a derived table, so the conditions filter the
	// rows the query returns, and marks the places of the filter, ORDER BY and pagination
	// after it. It is nil for any other query, whose conditions join its own WHERE.
	FilteredTemplate *SQLTemplate

	// FilteredCountTemplate counts the rows FilteredTemplate reads, for the Count terminal
	// once Where added a condition. It is nil when either template is nil.
	FilteredCountTemplate *SQLTemplate

	// InsertTarget is the table an INSERT writes, with the schema as the query writes it,
	// used by bulk-insert generation. It is zero for non-INSERT statements.
	InsertTarget TableName

	// RowModel is the table whose model the query's rows are read into, as the query
	// header's model: keyword names it, with the schema and name the catalogue holds it
	// under, or zero when the header names none.
	RowModel TableName

	// Template is the query's executable SQL as segments, which code generation renders for
	// its driver with emit_kit.Render. It is the zero template when the query has none.
	Template SQLTemplate

	// Parameters holds the fully typed query parameters.
	Parameters []QueryParameter

	// OutputColumns holds the fully typed output columns.
	OutputColumns []OutputColumn

	// GroupByKey holds the column(s) used for one-to-many grouping, if any.
	GroupByKey []string

	// InsertColumns holds the INSERT target column names recorded by the dialect.
	InsertColumns []string

	// AllowedColumns holds the columns that can be used in runtime WHERE and ORDER BY
	// clauses.
	AllowedColumns []AllowedColumn

	// RowShape says how the rows the query returns relate to the rows it reads.
	RowShape RowShape

	// ResultShape records how the query's own clauses use its result columns.
	ResultShape ResultShape

	// Line is the line number of the query in the source file.
	Line int

	// Command is the execution pattern declared by the sgl.query directive.
	Command QueryCommand

	// IsDynamic indicates the query's method prepares its arguments at call time, because it
	// has a sortable input, an optional parameter or a clamped LIMIT/OFFSET parameter.
	IsDynamic bool

	// DynamicRuntime indicates this query uses dynamic: runtime to generate a fluent runtime
	// builder instead of a standard method.
	DynamicRuntime bool

	// ReadsResultRows reports whether a runtime builder filters the statement's result rows.
	//
	// The statement may pick rows with LIMIT, OFFSET, FETCH, DISTINCT ON, or QUALIFY. The
	// builder wraps its result in a derived table and uses output column names.
	ReadsResultRows bool

	// ReadOnly indicates the query does not modify data. Downstream consumers can use this
	// to route read-only queries to read replicas.
	ReadOnly bool

	// Optional reports that the query header set optional: true. For a command:one query it
	// makes a zero-row result return (row, false, nil) instead of the driver no-rows
	// sentinel, and the emitter widens the method signature to (row, bool, error).
	Optional bool

	// Complete reports that the query header set complete: true. For a command:batch query
	// it makes the method return an error when the database wrote a different number of rows
	// from the number it was given.
	Complete bool `json:",omitempty" analysis:"optional"`
}

// ResultShape records how a query's own clauses use its result columns, which an emitter
// that rewrites a column in the select list, such as a cast to text or a conversion to
// JSON, must leave meaning the same.
type ResultShape struct {
	// Grouped lists the output aliases that GROUP BY can read from the select list.
	Grouped []int `json:",omitempty"`

	// Named lists the result columns an ORDER BY names by their output name, which an engine
	// reads as the select list's value rather than the table's.
	Named []int

	// Distinct reports a plain DISTINCT quantifier, which compares the values of every
	// result column. DISTINCT ON compares only its own keys and is not reported.
	Distinct bool

	// Compound reports a UNION, INTERSECT or EXCEPT, whose other branches the select list of
	// the first does not cover.
	Compound bool

	// Ordinal reports an ORDER BY or GROUP BY item written as a position, which may name any
	// result column.
	Ordinal bool
}

// GroupedProjection exposes the native result of a grouped statement for a driver that
// must convert a grouping alias for scanning.
type GroupedProjection struct {
	// Qualifier names the native result relation for runtime filters and sorts.
	Qualifier string

	// Count counts groups with the runtime builder's predicates on the grouped rows.
	Count *SQLTemplate

	// Rows projects the result columns of the native grouped statement.
	Rows SQLTemplate
}

// AllowedColumn represents a column available for runtime query building.
type AllowedColumn struct {
	// Name is the column's output (result-set) name, which is what a caller passes to the
	// runtime builder's Where and OrderBy methods.
	Name string

	// SourceExpression is the qualified source reference the builder emits into the SQL in
	// place of the caller's text (for example "users.email"). It is unambiguous across joins
	// and references the real column behind an aliased projection.
	SourceExpression string

	// SourceQualifier is the table reference that qualifies the source column, or empty when
	// the column is unqualified. Together with SourceColumn it names the column without the
	// ambiguity of a dotted SourceExpression when an identifier holds a dot itself.
	SourceQualifier string

	// SourceColumn is the name of the source column, unquoted.
	SourceColumn string

	// SQLType is the column's resolved SQL type.
	SQLType SQLType
}

// ColumnOrigin identifies the catalogue column whose value a projection carries. The zero
// value means the projection has no single known catalogue source.
type ColumnOrigin struct {
	// Table is the resolved catalogue relation.
	Table TableName

	// Column is the column's name in Table.
	Column string
}

// OutputColumn is a fully typed output column.
type OutputColumn struct {
	// Origin is the catalogue column this projection reads through any CTEs and derived
	// tables. The Source fields describe the column as referenced in this query's scope.
	Origin ColumnOrigin

	// Declaration retains the original destination spelling and its location.
	Declaration *TypeDeclaration `json:"-"`

	// Name is the column name or alias.
	Name string

	// SourceTable is the source table of a direct or cast-only column projection.
	SourceTable string

	// SourceSchema is the schema of SourceTable, when known, so a lookup against the
	// catalogue is unambiguous even when two schemas hold a table of the same name. Empty
	// for CTE/derived sources or when the schema could not be attributed.
	SourceSchema string

	// SourceColumn is the source column name of a direct or cast-only projection.
	SourceColumn string

	// SourceQualifier is the table reference that qualifies SourceColumn in the FROM clause.
	//
	// Holds the alias when the query aliased the table, otherwise the table or CTE name. The
	// dynamic runtime builder emits "<SourceQualifier>.<SourceColumn>" so a filter or
	// ordering on a projected column is unambiguous across joins and references the real
	// column rather than the caller's text. Empty when no qualifier is known.
	SourceQualifier string

	// EmbedTable is the table or view named by the embed directive that holds the column,
	// for embedded columns.
	EmbedTable string

	// EmbedName names the embed group that holds the column. The name is the directive's as:
	// value, or EmbedTable when as: is absent.
	//
	// The emitter names the nested field and its struct type after it and groups an embed's
	// columns by it, so two embeds of one table (the two sides of a self-join) stay apart.
	// It is empty for a column that is not embedded. An emitter reading an embedded column
	// with an empty EmbedName uses EmbedTable.
	EmbedName string

	// SQLType is the resolved SQL type.
	SQLType SQLType

	// Nullable indicates whether the column can be NULL, accounting for JOIN nullability,
	// expression nullability, and aggregate behaviour.
	Nullable bool

	// IsEmbedded indicates this column is part of a sgl.embed group.
	IsEmbedded bool

	// EmbedIsOuter indicates the embedded table was introduced via LEFT, RIGHT, or FULL
	// JOIN. When true, the emitter generates a pointer type for the embedded struct (nil
	// when no matching row exists).
	EmbedIsOuter bool
}

// QueryParameter is a fully typed query parameter.
type QueryParameter struct {
	// Origin is the catalogue column this parameter is compared with or assigned to when its
	// eligible uses agree on one column. A converting cast or LIKE pattern has none.
	Origin ColumnOrigin

	// DefaultLimit holds the default value applied when the caller omits a numeric parameter
	// (e.g. a LIMIT page size), from sgl.param's default: quality.
	DefaultLimit *int

	// MaxLimit holds the inclusive maximum enforced at call time for a numeric parameter
	// (e.g. a LIMIT cap), from sgl.param's max: quality.
	MaxLimit *int

	// Declaration retains the original destination spelling and its location.
	Declaration *TypeDeclaration `json:"-"`

	// NonNullElements records element nullability, where true means non-null, false means
	// nullable, and nil uses the generation default. Parameter directives override column
	// settings, and quantified comparisons require non-null elements.
	NonNullElements *bool

	// Name is the parameter name from sgl.param directive, or inferred from the column name.
	Name string

	// Placeholder preserves a named placeholder's identity when its parameter is renamed. An
	// empty value means the parameter uses its Name or binds by position.
	Placeholder string

	// SortableColumns holds the allowed ORDER BY column names from a sgl.sortable
	// directive's columns: option.
	SortableColumns []string

	// SQLType is the resolved SQL type.
	SQLType SQLType

	// Number is the positional parameter number.
	Number int

	// Nullable indicates whether the parameter accepts NULL values.
	Nullable bool

	// IsSlice indicates the parameter expands to multiple values (sgl.param kind: slice).
	IsSlice bool

	// IsOptional indicates the parameter accepts an omitted value, which binds NULL without
	// changing the SQL (sgl.param optional: true).
	IsOptional bool

	// Kind identifies the directive kind that declared this parameter.
	Kind ParameterDirectiveKind

	// Context records the SQL clause the parameter was found in. LIMIT/OFFSET contexts drive
	// integer typing, the non-negative clamp, and the generated `int` field type.
	Context ParameterContext
}

// IsPaginationBound reports whether the parameter binds a LIMIT or OFFSET clause, which
// makes it a non-negative integer with a generated `int` field and optional default/max
// clamping.
//
// Returns bool which is true when the parameter binds a LIMIT or OFFSET clause.
func (p *QueryParameter) IsPaginationBound() bool {
	return p.Context == ParameterContextLimit || p.Context == ParameterContextOffset
}
