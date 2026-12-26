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

// Package sqlanalysis holds the SQL facts produced by analysing schema and queries.
package sqlanalysis

import (
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Analysis is the catalogue, queries and SQL findings from one run.
type Analysis struct {
	// Catalogue is the resolved schema.
	Catalogue *sqlmodel.Catalogue

	// Queries holds the queries in input order, including queries with findings.
	Queries []*Query

	// Diagnostics holds the SQL findings in source order.
	Diagnostics []diag.SourceError
}

// Err reports when any SQL finding has error severity.
//
// Returns error which wraps ErrDiagnostics, or nil.
func (a *Analysis) Err() error { return fault.DiagnosticsErr(a.Diagnostics) }

// NullabilityOverride sets collection element nullability for a column or SQL type.
type NullabilityOverride struct {
	// Column names a catalogue column as table.column or schema.table.column.
	Column string

	// SQLTypeName names the type when the override applies to every value of that type.
	SQLTypeName string

	// NonNullElements is true when the elements cannot hold NULL.
	NonNullElements bool
}

// Query describes a named SQL statement as its dialect resolved it.
type Query struct {
	// Name is the name from the query directive.
	Name string

	// Filename is the query's source file.
	Filename string

	// SQL is the original query block.
	SQL string

	// Description is the prose documented on the query.
	Description string

	// Statement is the principal SQL statement's keyword when known.
	Statement string

	// Projections locates each select or returning item, counting a star as one item.
	Projections []diagbuild.TextSpan

	// OutputItems maps each expanded output to the zero-based projection item that supplies
	// it.
	OutputItems []int

	// Placeholders locates the SQL occurrences in source order.
	Placeholders []Placeholder

	// Parameters holds the resolved SQL parameters in binding order.
	Parameters []sqlmodel.QueryParameter

	// OutputColumns describes the returned columns in order.
	OutputColumns []sqlmodel.OutputColumn

	// AllowedColumns describes the columns exposed to runtime filtering and ordering.
	AllowedColumns []sqlmodel.AllowedColumn

	// GroupByKey lists the columns named by the grouping directive.
	GroupByKey []string

	// RowShape describes how the statement determines its rows.
	RowShape sqlmodel.RowShape

	// ResultShape identifies result columns referenced by the query's clauses.
	ResultShape sqlmodel.ResultShape

	// Span covers the statement in Filename.
	Span diagbuild.TextSpan

	// DirectiveLine is the one-based line of the query directive.
	DirectiveLine int

	// Command is the requested execution cardinality or operation from the directive.
	Command sqlmodel.QueryCommand

	// ReadsResultRows reports a runtime filter applied to the returned rows.
	ReadsResultRows bool

	// IsDynamic reports a query with dynamic SQL arguments.
	IsDynamic bool

	// ReadOnly reports whether the statement may be routed to a read-only connection.
	ReadOnly bool

	// DynamicRuntime records the dynamic runtime builder directive.
	DynamicRuntime bool

	// Optional records whether the declared one-row execution may return no row.
	Optional bool

	// Complete records whether a batch must write every row it is given.
	Complete bool `json:",omitempty" analysis:"optional"`
}

// Placeholder locates one use of a query parameter.
type Placeholder struct {
	// Name is the SQL name on a named placeholder.
	Name string

	// Span covers the placeholder in the query's file.
	Span diagbuild.TextSpan

	// Number is its numbered or anonymous position when the dialect records one.
	Number int
}
