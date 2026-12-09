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

type (
	// IdentifierQuote is how a dialect delimits an identifier, with the text before it and
	// the text after it. Facts.Quoting gives the one that escapes the closing text, and any
	// backslash, inside an identifier as the dialect's lexical rules say.
	IdentifierQuote = dialectport.IdentifierQuote

	// FilterSyntax describes what the generated runtime query builder may write into a
	// predicate it appends to a query, beyond what every dialect accepts.
	//
	// Every dialect accepts the comparisons =, <>, !=, <, >, <= and >=, LIKE, IS NULL, IS
	// NOT NULL, IN and NOT IN, and a filtered column written as a plain name or with one of
	// the dialect's JSON operators, which JSONOperators reads from Info.OperatorFeatures.
	FilterSyntax = dialectport.FilterSyntax

	// Affix is the text a dialect writes before and after something, such as "= ANY(" and
	// ")" around an array parameter. The zero Affix writes nothing, and where a form is
	// optional it means the dialect has none.
	Affix = dialectport.Affix

	// ColumnListSyntax describes how an engine matches a column list written after a CTE's
	// name, or after a derived table's or table's alias, against the columns the relation
	// returns. A list naming as many columns as the relation returns is always taken.
	//
	// The zero value refuses every list of another length.
	ColumnListSyntax = dialectport.ColumnListSyntax

	// FloatBitsSyntax describes how a dialect rebuilds a floating-point parameter from the
	// exact bits of its value, for drivers that would otherwise send the value as rounded
	// text.
	//
	// The zero value means the dialect needs no such transport.
	FloatBitsSyntax = dialectport.FloatBitsSyntax

	// ListSyntax describes how a dialect writes membership in a list of values the caller
	// supplies, which code generation writes for a slice parameter.
	//
	// SQL has no empty list, so an empty slice is written as a test of its own, in place of
	// the operator and its list together. A set with no rows serves, such as "IN (SELECT
	// NULL WHERE FALSE)", on a dialect that lets such a set's column compare with any type.
	// A dialect that gives the column a type of its own, as PostgreSQL types it text, writes
	// a test that takes its type from the value tested instead, such as "= ANY('{}')".
	ListSyntax = dialectport.ListSyntax

	// PaginationSyntax describes how a dialect writes the row limit and offset that the
	// generated runtime query builder appends.
	PaginationSyntax = dialectport.PaginationSyntax

	// OrderingSyntax describes where a dialect sorts NULL and how it writes a NULL placement
	// the generated runtime query builder asks for with NULLS FIRST or NULLS LAST.
	OrderingSyntax = dialectport.OrderingSyntax

	// CastForm is one way a dialect writes a conversion of a value to a type. It holds the
	// text before the value, between the value and the type, and after the type, such as
	// "CAST(", " AS " and ")".
	CastForm = dialectport.CastForm
)
