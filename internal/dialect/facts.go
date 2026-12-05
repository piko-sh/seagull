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

package dialect

import (
	"maps"
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Facts is what generated code, and the tools that run the generator, read about a
// dialect. It holds the dialect's name and family, how it writes parameters, identifiers,
// comments, lists, row limits and the predicates a runtime filter appends, the drivers it
// runs on and the statements that return rows.
//
// Info embeds the one Facts a dialect declares, and a Dialect's Info and an emitter's
// request carry a copy. Facts belong to the caller, which may keep or change them, and
// Clone copies one that shares no slice or map with it.
type Facts struct {
	// OperatorFeatures maps operator spellings to required expression features.
	//
	// Unlisted binary and comparison operators use ast.SQLFeatureBinaryArithmetic and
	// ast.SQLFeatureBinaryComparison respectively. ast.SQLFeatureIsNull marks comparisons
	// that treat NULL as a value and always return a non-null result.
	OperatorFeatures map[string]ast.ExpressionFeature

	// Placeholders describes how the dialect writes query parameters. It gives the forms a
	// query or a directive line may write one in, and the form the generated code executes.
	Placeholders Placeholders

	// IdentifierQuote is how the dialect delimits an identifier, which the generated code
	// writes when it names a column itself. Quoting adds the escape rule Lexical gives it.
	IdentifierQuote IdentifierQuote

	// Name identifies the dialect, such as postgres or cockroachdb. A dialect built with a
	// custom name reports that name here.
	Name string

	// Family names the base dialect whose syntax this dialect shares, such as postgres.
	// Tools use it to select shared behaviour.
	Family string

	// Comments describes the line comment syntax for query directives and generated SQL
	// comments.
	//
	// LinePrefix must open a line comment under Lexical.
	Comments ast.CommentStyle

	// TextType names the SQL type used to cast otherwise unreadable values to text. Empty
	// means the dialect provides no such type.
	TextType string

	// ToJSON names a function used to convert otherwise unreadable column values to JSON for
	// decoding. It is empty when the dialect provides none.
	ToJSON string

	// FloatBits describes how the dialect rebuilds a floating-point parameter from its exact
	// bits. The zero value means it needs no such transport.
	FloatBits FloatBitsSyntax

	// Filters describes what the generated runtime query builder may write into a predicate
	// it appends. That is the dialect's extra comparison operators, the functions that read
	// a path from a JSON column, and the conversions a filtered column may take.
	Filters FilterSyntax

	// Lists describes membership tests for caller-supplied lists, including empty IN and NOT
	// IN tests and optional array forms.
	Lists ListSyntax

	// Pagination describes how the dialect writes the row limit and offset the generated
	// runtime query builder appends. Every dialect must give the form of the limit.
	Pagination PaginationSyntax

	// Drivers lists supported Go driver module paths in preference order. Emitters use the
	// first recognised driver unless one is explicitly selected.
	Drivers []string

	// Lexical defines the dialect's SQL quoting, comments, placeholders and statement
	// boundaries. The zero value uses standard SQL rules.
	Lexical sqllex.Rules

	// MaxParameters is the most parameters one statement may bind, which the generated code
	// respects when it expands a slice or batches rows. Zero means the engine sets no limit,
	// and the generated code keeps to a conservative default.
	MaxParameters int

	// Identifiers is how the dialect treats the letter case of identifiers. Its parser folds
	// the identifiers it reads accordingly, so the analyser compares names exactly, or
	// regardless of case when the dialect matches them that way, and a schema catalogue
	// built for it records the rule.
	Identifiers sqlmodel.IdentifierCase

	// Returning lists statement kinds that support RETURNING. An empty set means none are
	// supported.
	Returning ast.DataChange

	// Ordering describes where the dialect sorts NULL and how it writes a NULL placement the
	// generated runtime query builder asks for.
	Ordering OrderingSyntax
}

// Clone returns a copy of the Facts that shares no slice or map with them, whose
// IdentifierQuote escapes as Quoting says. The lexical rules' callbacks are shared, as a
// function cannot be copied.
//
// Returns Facts which is the copy, with a nil slice or map left nil, or the zero Facts
// for a nil receiver.
func (facts *Facts) Clone() Facts {
	if facts == nil {
		return Facts{}
	}
	clone := *facts
	clone.IdentifierQuote = facts.Quoting()
	clone.OperatorFeatures = maps.Clone(facts.OperatorFeatures)
	clone.Placeholders.Sigils = slices.Clone(facts.Placeholders.Sigils)
	clone.Filters.Operators = slices.Clone(facts.Filters.Operators)
	clone.Filters.JSONPathFunctions = slices.Clone(facts.Filters.JSONPathFunctions)
	clone.Filters.Casts = slices.Clone(facts.Filters.Casts)
	clone.Filters.CastTypes = slices.Clone(facts.Filters.CastTypes)
	clone.Drivers = slices.Clone(facts.Drivers)
	clone.Lexical = sqllex.CloneRules(facts.Lexical)
	return clone
}

// JSONOperators lists the dialect's operators that read a path from a JSON value, such as
// -> and ->>, in sorted order, or nothing when it has none. A filtered column may be
// written with one of them.
//
// Returns []string which holds the operators, or nil for a nil receiver.
func (facts *Facts) JSONOperators() []string {
	if facts == nil {
		return nil
	}
	return JSONOperators(facts.OperatorFeatures)
}

// Quoting returns IdentifierQuote with the escape rule Lexical gives the identifiers it
// delimits, so an identifier it quotes reads back whole.
//
// Returns IdentifierQuote which delimits identifiers, or the zero IdentifierQuote for a
// nil receiver.
func (facts *Facts) Quoting() IdentifierQuote {
	if facts == nil {
		return IdentifierQuote{}
	}
	quote := facts.IdentifierQuote
	quote.escape, _ = identifierEscape(quote.Open, &facts.Lexical.Quotes)
	return quote
}
