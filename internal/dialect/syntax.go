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
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqllex"
)

// backslash escapes the byte after it inside a quoted token whose escape rule allows it.
const backslash = `\`

// IdentifierQuote is how a dialect delimits an identifier, with the text before it and
// the text after it. Facts.Quoting gives the one that escapes the closing text, and any
// backslash, inside an identifier as the dialect's lexical rules say.
type IdentifierQuote struct {
	// Open is the text before the identifier, such as a double quote or a backtick.
	Open string

	// Close is the text after the identifier, usually the same as Open.
	Close string

	// escape is how the closing text is escaped inside the identifier, which Facts.Quoting
	// reads from the lexical rules. The zero value doubles it, as standard SQL does.
	escape sqllex.EscapeMode
}

// Quote delimits an identifier, escaping any closing text inside it.
//
// The closing text is doubled, or follows a backslash where the escape rule takes only a
// backslash. A backslash is itself escaped where the rule reads one as an escape.
//
// Takes name (string) which is the raw identifier.
//
// Returns string which is the delimited identifier, or name unchanged when the quote has
// no closing text.
func (quote IdentifierQuote) Quote(name string) string {
	if quote.Close == "" {
		return name
	}
	escaped := name
	if quote.escape != sqllex.EscapeDoubled {
		escaped = strings.ReplaceAll(escaped, backslash, backslash+backslash)
	}
	closing := quote.Close + quote.Close
	if quote.escape == sqllex.EscapeBackslash {
		closing = backslash + quote.Close
	}
	return quote.Open + strings.ReplaceAll(escaped, quote.Close, closing) + quote.Close
}

// identifierEscape returns the escape rule of the quoted identifiers an opening text
// starts under a dialect's quote rules.
//
// A [...] identifier escapes its closing bracket by doubling it.
//
// Takes open (string) which is the text before the identifier.
// Takes quotes (*sqllex.QuoteRules) which are the dialect's quote rules.
//
// Returns sqllex.EscapeMode which is the rule, doubling when the opening text starts no
// quoted identifier.
// Returns bool which is true when the opening text starts a quoted identifier.
func identifierEscape(open string, quotes *sqllex.QuoteRules) (sqllex.EscapeMode, bool) {
	switch {
	case open == `"` && quotes.DoubleQuote == sqllex.DoubleQuoteIdentifier:
		return quotes.DoubleQuoteEscape, true
	case open == "`" && quotes.Backticks:
		return quotes.BacktickEscape, true
	case open == "[" && quotes.Brackets:
		return sqllex.EscapeDoubled, true
	}
	return sqllex.EscapeDoubled, false
}

// FilterSyntax describes what the generated runtime query builder may write into a
// predicate it appends to a query, beyond what every dialect accepts.
//
// Every dialect accepts the comparisons =, <>, !=, <, >, <= and >=, LIKE, IS NULL, IS NOT
// NULL, IN and NOT IN, and a filtered column written as a plain name or with one of the
// dialect's JSON operators, which JSONOperators reads from Info.OperatorFeatures.
type FilterSyntax struct {
	// Operators lists the dialect's further comparison operators a predicate may use, as the
	// dialect spells them, such as ILIKE. The builder leaves out an operator that contains
	// the text of an anonymous placeholder, which it could not tell apart from one.
	Operators []string

	// JSONPathFunctions lists the functions that read a path from a JSON column, called as
	// function(column, 'path'), that a filtered column may be written with, such as
	// json_extract.
	JSONPathFunctions []string

	// Casts lists the forms in which a filtered column may be converted to one of CastTypes,
	// such as CAST(column AS type), which the builder accepts from its caller and writes. It
	// is empty when the builder accepts no conversion.
	Casts []CastForm

	// CastTypes lists allowed cast targets in the dialect's spelling. Matching ignores case,
	// and callers cannot supply arbitrary type text.
	CastTypes []string
}

// Affix is the text a dialect writes before and after something, such as "= ANY(" and ")"
// around an array parameter. The zero Affix writes nothing, and where a form is optional
// it means the dialect has none.
type Affix struct {
	// Before is written before the thing.
	Before string

	// After is written after the thing.
	After string
}

// ColumnListSyntax describes how an engine matches a column list written after a CTE's
// name, or after a derived table's or table's alias, against the columns the relation
// returns. A list naming as many columns as the relation returns is always taken.
//
// The zero value refuses every list of another length.
type ColumnListSyntax struct {
	// ShortCTE takes a CTE column list naming fewer columns than the CTE returns, renaming
	// the leading columns and keeping the rest.
	ShortCTE bool

	// SurplusCTE takes a CTE column list naming more columns than the CTE returns, ignoring
	// the surplus names.
	SurplusCTE bool

	// ShortDerived takes a derived table's or table's alias list naming fewer columns than
	// the relation returns, renaming the leading columns and keeping the rest.
	ShortDerived bool

	// NoDerivedLists refuses a column list after a derived table's alias.
	NoDerivedLists bool
}

// FloatBitsSyntax describes how a dialect rebuilds a floating-point parameter from the
// exact bits of its value, for drivers that would otherwise send the value as rounded
// text.
//
// The zero value means the dialect needs no such transport.
type FloatBitsSyntax struct {
	// Single names the unsigned integer type that holds the bits of a single-precision
	// value.
	Single string

	// Double names the unsigned integer type that holds the bits of a double-precision
	// value.
	Double string

	// Arrow separates a lambda's parameter from its body, which rebuilds each element of a
	// composite value.
	Arrow string
}

// ListSyntax describes how a dialect writes membership in a list of values the caller
// supplies, which code generation writes for a slice parameter.
//
// SQL has no empty list, so an empty slice is written as a test of its own, in place of
// the operator and its list together. A set with no rows serves, such as "IN (SELECT NULL
// WHERE FALSE)", on a dialect that lets such a set's column compare with any type. A
// dialect that gives the column a type of its own, as PostgreSQL types it text, writes a
// test that takes its type from the value tested instead, such as "= ANY('{}')".
type ListSyntax struct {
	// EmptyMembership is written in place of IN and its list when the slice is empty. It is
	// a test no row passes, whatever the type of the value tested, such as "IN (SELECT NULL
	// WHERE FALSE)" or "= ANY('{}')".
	EmptyMembership string

	// EmptyExclusion is written in place of NOT IN and its list when the slice is empty. It
	// is a test every row passes, whatever the type of the value tested, such as "NOT IN
	// (SELECT NULL WHERE FALSE)" or "<> ALL('{}')".
	EmptyExclusion string

	// ArrayMembership is written around one placeholder bound to the whole slice as an
	// array, in place of IN and its list, such as "= ANY(" and ")". It is zero when the
	// dialect cannot test membership of an array parameter.
	ArrayMembership Affix

	// ArrayExclusion is written around one placeholder bound to the whole slice as an array,
	// in place of NOT IN and its list, such as "<> ALL(" and ")". It is zero when
	// ArrayMembership is.
	ArrayExclusion Affix

	// JSONMembership encloses a placeholder bound to one JSON array in place of IN and its
	// list.
	JSONMembership Affix

	// JSONExclusion encloses the same placeholder in place of NOT IN and its list. Both JSON
	// forms are zero when the dialect has no such syntax.
	JSONExclusion Affix

	// SliceType is written around the type of a typed placeholder that binds a whole slice
	// in an IN list, such as "Array(" and ")" for ClickHouse's {ids:Array(UInt32)}. It is
	// zero when the dialect has no typed placeholder form.
	SliceType Affix
}

// PaginationSyntax describes how a dialect writes the row limit and offset that the
// generated runtime query builder appends.
type PaginationSyntax struct {
	// Limit is written around the row limit, such as "LIMIT " and "", or "FETCH NEXT " and "
	// ROWS ONLY".
	Limit Affix

	// Offset is written around the number of rows skipped, such as "OFFSET " and "".
	Offset Affix

	// UnboundedLimit is the limit written before an offset that comes without one, for a
	// dialect that accepts an offset only after a limit, such as "-1". It is empty when an
	// offset may stand alone.
	UnboundedLimit string

	// DerivedOrderLimit is the limit written inside a derived table so the engine keeps the
	// table's ORDER BY, for a dialect that may drop the order of a derived table without a
	// limit, such as MySQL's "18446744073709551615". It is empty when the order survives.
	DerivedOrderLimit string

	// OffsetFirst reports a dialect that writes the offset before the limit.
	OffsetFirst bool

	// CompoundBindsLastBranch reports a dialect that applies an ORDER BY or a limit written
	// after a compound statement, such as a UNION ALL, to its last branch alone, as
	// ClickHouse does. A builder wraps such a statement before ordering or limiting it.
	CompoundBindsLastBranch bool
}

// OrderingSyntax describes where a dialect sorts NULL and how it writes a NULL placement
// the generated runtime query builder asks for with NULLS FIRST or NULLS LAST.
type OrderingSyntax struct {
	// NullsFirstAscending reports that NULL sorts before every value in an ascending key
	// that names no placement.
	NullsFirstAscending bool

	// NullsFirstDescending reports that NULL sorts before every value in a descending key
	// that names no placement.
	NullsFirstDescending bool

	// NullsByIsNull reports a dialect without NULLS FIRST and NULLS LAST, such as MySQL,
	// whose placement other than its own is written as a key on whether the column is NULL.
	NullsByIsNull bool

	// DistinctNullsDefaultOnly reports a dialect that refuses a placement other than its own
	// in a SELECT DISTINCT, as CockroachDB does, since the placement is a key the select
	// list does not hold.
	DistinctNullsDefaultOnly bool
}

// CastForm is one way a dialect writes a conversion of a value to a type. It holds the
// text before the value, between the value and the type, and after the type, such as
// "CAST(", " AS " and ")".
type CastForm struct {
	// Before is written before the value.
	Before string

	// Middle is written between the value and the type.
	Middle string

	// After is written after the type.
	After string
}

// JSONOperators returns the operators a dialect's OperatorFeatures maps to the JSON
// expression feature, such as -> and ->>, in sorted order.
//
// Takes features (map[string]ast.ExpressionFeature) which is the dialect's
// Info.OperatorFeatures.
//
// Returns []string which holds the JSON operators, or nil when there are none.
func JSONOperators(features map[string]ast.ExpressionFeature) []string {
	var operators []string
	for operator, feature := range features {
		if feature == ast.SQLFeatureJSONOp {
			operators = append(operators, operator)
		}
	}
	slices.Sort(operators)
	return operators
}
