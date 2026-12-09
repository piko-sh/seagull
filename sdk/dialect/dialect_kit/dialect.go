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

package dialect_kit

import (
	dialectport "seagull.sh/seagull/internal/dialect"
)

const (
	// UngroupedColumnsNullable is an engine that returns the query's one row, reading such a
	// column from one of the rows the query read, or NULL when it read none, so the analyser
	// types the column nullable.
	UngroupedColumnsNullable = dialectport.UngroupedColumnsNullable

	// UngroupedColumnsWarned is an engine whose mode decides. It rejects the query in its
	// default mode and otherwise returns the row as UngroupedColumnsNullable describes, so
	// the analyser warns and types the column nullable.
	UngroupedColumnsWarned = dialectport.UngroupedColumnsWarned

	// UngroupedColumnsRejected is an engine that rejects the query, so the analyser reports
	// an error.
	UngroupedColumnsRejected = dialectport.UngroupedColumnsRejected

	// ViewsFollow is an engine whose views keep reading a renamed table, binding it by
	// identity as PostgreSQL does or rewriting their definitions as SQLite does. A view
	// cannot follow a dropped table, so on a drop it is as ViewsBreak.
	ViewsFollow = dialectport.ViewsFollow

	// ViewsRefuse is an engine that refuses to rename or drop a table a view reads, as
	// CockroachDB refuses both and PostgreSQL refuses a drop without CASCADE.
	ViewsRefuse = dialectport.ViewsRefuse

	// ViewsBreak is an engine whose views name the tables they read, so a view reading a
	// renamed or dropped table fails until a relation of the name exists again, as MySQL,
	// MariaDB, ClickHouse and DuckDB do, and SQLite does after a drop.
	ViewsBreak = dialectport.ViewsBreak
)

type (
	// Info describes a dialect's identity, its comment and parameter syntax, the expressions
	// it supports and the optional statement features it offers.
	//
	// Each call to a dialect's Info method gives the caller an independent value. Copy any
	// retained maps and slices with Clone before returning them.
	Info = dialectport.Info

	// ViewDependencyRule is what renaming or dropping a table does to the views that read
	// it, as Info.ViewsOnRename and Info.ViewsOnDrop declare it.
	ViewDependencyRule = dialectport.ViewDependencyRule

	// UngroupedColumnRule is how an engine treats a column a query reads outside every
	// aggregate when the query aggregates without a GROUP BY clause, as
	// Info.UngroupedColumns declares it.
	UngroupedColumnRule = dialectport.UngroupedColumnRule

	// CoreTypes names the dialect's own types for the values the analyser types itself
	// rather than reading them from a column or a function signature. A dialect builds each
	// with its own normaliser, so the analyser never invents an engine's type name.
	CoreTypes = dialectport.CoreTypes

	// RowRelation is a relation of a query that the query names where a value is expected,
	// as RowValueTyperPort types it.
	RowRelation = dialectport.RowRelation

	// ResultProblem is why a dialect's drivers cannot read a value a query returns, as a
	// ResultCheckerPort reports it.
	ResultProblem = dialectport.ResultProblem

	// CallArgument is an argument of a function call as an ArgumentCoercerPort sees it.
	CallArgument = dialectport.CallArgument

	// ArgumentCoercion is how an engine converts a function's argument to the type of its
	// parameter, as an ArgumentCoercerPort reports it.
	ArgumentCoercion = dialectport.ArgumentCoercion
)
