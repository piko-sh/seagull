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

// Package analysis exposes the experimental SQL facts returned by seagull.Analyser.
package analysis

import (
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/sqlanalysis"
	"seagull.sh/seagull/internal/sqlmodel"
)

type (
	// Analysis holds the catalogue, SQL queries and diagnostic findings.
	Analysis = sqlanalysis.Analysis

	// NullabilityOverride sets collection element nullability in SQL analysis.
	NullabilityOverride = sqlanalysis.NullabilityOverride

	// Query describes a resolved SQL query.
	Query = sqlanalysis.Query

	// Catalogue describes the resolved SQL schema.
	Catalogue = sqlmodel.Catalogue

	// Placeholder locates one use of a SQL parameter.
	Placeholder = sqlanalysis.Placeholder

	// QueryParameter describes a SQL parameter.
	QueryParameter = sqlmodel.QueryParameter

	// OutputColumn describes a projected SQL column.
	OutputColumn = sqlmodel.OutputColumn

	// SQLType describes a dialect's resolved type.
	SQLType = sqlmodel.SQLType

	// RowShape describes how a query determines which rows to return.
	RowShape = sqlmodel.RowShape

	// SourceOrigin identifies the input that owns a diagnostic filename.
	SourceOrigin = diag.SourceOrigin

	// SourceError describes a diagnostic in a source file.
	SourceError = diag.SourceError

	// Span locates source bytes using one-based line and byte-column numbers.
	Span = diagbuild.TextSpan

	// QueryCommand names the execution pattern declared on a query.
	QueryCommand = sqlmodel.QueryCommand

	// RowQuantifier names the quantifier a query writes after SELECT.
	RowQuantifier = sqlmodel.RowQuantifier

	// ResultShape identifies result columns referenced by SQL clauses.
	ResultShape = sqlmodel.ResultShape

	// GroupedProjection reads native grouped rows before a driver converts their output.
	GroupedProjection = sqlmodel.GroupedProjection

	// AllowedColumn describes a column exposed for runtime filtering or sorting.
	AllowedColumn = sqlmodel.AllowedColumn

	// ColumnOrigin identifies the catalogue column supplying a query value.
	ColumnOrigin = sqlmodel.ColumnOrigin
)

const (
	// OriginUnspecified identifies a diagnostic with no known source file.
	OriginUnspecified = diag.OriginUnspecified

	// OriginMigration identifies a file in the migration input.
	OriginMigration = diag.OriginMigration

	// OriginQuery identifies a file in the query input.
	OriginQuery = diag.OriginQuery

	// OriginSchema identifies a name supplied by a declared or live schema source.
	OriginSchema = diag.OriginSchema

	// QueryCommandOne requests one result row.
	QueryCommandOne = sqlmodel.QueryCommandOne

	// RowQuantifierNone is a SELECT with no quantifier.
	RowQuantifierNone = sqlmodel.RowQuantifierNone

	// RowQuantifierAll is SELECT ALL, which keeps duplicate rows as no quantifier does.
	RowQuantifierAll = sqlmodel.RowQuantifierAll

	// RowQuantifierDistinct is SELECT DISTINCT, which compares every result column.
	RowQuantifierDistinct = sqlmodel.RowQuantifierDistinct

	// RowQuantifierDistinctOn names the SELECT DISTINCT ON quantifier.
	RowQuantifierDistinctOn = sqlmodel.RowQuantifierDistinctOn

	// QueryCommandMany returns a slice of rows.
	QueryCommandMany = sqlmodel.QueryCommandMany

	// QueryCommandExec executes without returning rows.
	QueryCommandExec = sqlmodel.QueryCommandExec

	// QueryCommandExecResult returns the driver's execution result.
	QueryCommandExecResult = sqlmodel.QueryCommandExecResult

	// QueryCommandExecRows returns the affected row count.
	QueryCommandExecRows = sqlmodel.QueryCommandExecRows

	// QueryCommandBatch executes using the driver's batch strategy.
	QueryCommandBatch = sqlmodel.QueryCommandBatch

	// QueryCommandStream returns an iterator over rows.
	QueryCommandStream = sqlmodel.QueryCommandStream

	// QueryCommandCopyFrom uses the driver's bulk-insert strategy, such as PostgreSQL COPY.
	QueryCommandCopyFrom = sqlmodel.QueryCommandCopyFrom

	// QueryCommandAsyncExec declares an asynchronously executed SQL command.
	QueryCommandAsyncExec = sqlmodel.QueryCommandAsyncExec
)
