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

package sqltemplate

import (
	"slices"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// unmatched marks an occurrence not yet matched to a parameter.
	unmatched = -1

	// clauseCount is how many clauses a dynamic query edits. They are the filter, ORDER BY
	// and pagination.
	clauseCount = 3
)

// occurrence is one placeholder of the statement, matched to the parameter it binds.
type occurrence struct {
	// sigil is the form the placeholder is written in.
	sigil dialect.PlaceholderSigil

	// span covers the placeholder in Input.SQL.
	span ast.Span

	// typeSpan covers the type a typed form writes, and is zero otherwise.
	typeSpan ast.Span

	// operator covers the IN, or NOT IN, of the list the placeholder is the sole element of,
	// and is zero when it is no such element.
	operator ast.Span

	// list covers that list from its opening parenthesis through its closing one.
	list ast.Span

	// nullTest covers a slice parameter's IS [NOT] NULL test, or is zero otherwise.
	nullTest ast.Span

	// parameter is the index into the query's Parameters of the parameter it binds.
	parameter int

	// number is the parameter number a numbered form carries, as the dialect recorded it or,
	// when it recorded none, as the placeholder writes it.
	number int

	// negated reports a list written NOT IN.
	negated bool

	// nullNegated reports a null test written IS NOT NULL or NOTNULL.
	nullNegated bool
}

// parameterIndex finds the parameter a placeholder binds, by the placeholder's name or
// number.
type parameterIndex struct {
	// byName maps placeholder identifiers to parameters before filling gaps with display
	// names.
	byName map[string]int

	// byNumber maps each positive parameter number to the first parameter that carries it.
	byNumber map[int]int
}

// newParameterIndex indexes the query's parameters by placeholder name and number.
//
// Takes parameters ([]sqlmodel.QueryParameter) which are the query's parameters.
//
// Returns parameterIndex which finds them.
func newParameterIndex(parameters []sqlmodel.QueryParameter) parameterIndex {
	index := parameterIndex{byName: make(map[string]int, len(parameters)), byNumber: make(map[int]int, len(parameters))}
	for position := range parameters {
		identifier := parameters[position].Placeholder
		if _, seen := index.byName[identifier]; identifier != "" && !seen {
			index.byName[identifier] = position
		}
	}
	for position := range parameters {
		identifier := parameters[position].Placeholder
		if identifier == "" {
			identifier = parameters[position].Name
		}
		if _, seen := index.byName[identifier]; identifier != "" && !seen {
			index.byName[identifier] = position
		}
		if _, seen := index.byNumber[parameters[position].Number]; parameters[position].Number > 0 && !seen {
			index.byNumber[parameters[position].Number] = position
		}
	}
	return index
}

// named finds a parameter by its original placeholder identifier or display name.
//
// Original identifiers take precedence over display names inferred from SQL context.
//
// Takes name (string) which is the placeholder's name.
//
// Returns int which is the parameter's index, or unmatched.
func (index parameterIndex) named(name string) int {
	if position, found := index.byName[name]; found && name != "" {
		return position
	}
	return unmatched
}

// numbered returns the parameter a numbered placeholder binds.
//
// Takes number (int) which is the placeholder's number.
//
// Returns int which is the parameter's index, or unmatched.
func (index parameterIndex) numbered(number int) int {
	if position, found := index.byNumber[number]; found && number > 0 {
		return position
	}
	return unmatched
}

// matchPlaceholders matches SQL placeholders to their declared parameters.
//
// It uses each form's number, name or position and reports inconsistent spans or
// unmatched placeholders as broken invariants.
//
// Takes built (*Built) which receives the matched pagination count.
//
// Returns bool which is false when an invariant is broken.
func (b *builder) matchPlaceholders(built *Built) bool {
	parameters := b.input.Query.Parameters
	index := newParameterIndex(parameters)
	occurrences := make([]occurrence, 0, len(b.spans.Placeholders))
	highest := 0
	for _, placeholder := range b.spans.Placeholders {
		current, inside := b.occurrenceOf(placeholder)
		if !inside {
			b.report(diag.CodeInternalNilGuard, ast.Span{}, "the dialect located a placeholder outside the query's statement")
			return false
		}
		switch current.sigil.Kind {
		case dialect.PlaceholderNamed:
			current.parameter = index.named(placeholder.Name)
		case dialect.PlaceholderAnonymous:
			current.parameter = index.numbered(highest + 1)
		default:
			current.parameter = index.numbered(current.number)
		}
		if current.parameter != unmatched {
			highest = max(highest, parameters[current.parameter].Number)
			if placeholder.Span == b.input.Analysis.LimitParameter {
				built.LimitParameter = current.parameter + 1
			}
		}
		occurrences = append(occurrences, current)
	}
	for position := range occurrences {
		if occurrences[position].parameter == unmatched {
			b.report(diag.CodeInternalNilGuard, occurrences[position].span, "the placeholder %s matches none of the query's parameters",
				b.input.SQL[occurrences[position].span.Start:occurrences[position].span.End])
			return false
		}
	}
	b.occurrences = occurrences
	b.detectSliceNullTests()
	return b.checkCoverage()
}

// detectSliceNullTests marks null tests that use a slice placeholder on its own.
//
// For each parameter, the number of candidate spans must match the number of tests the
// parser found for that parameter alone. This keeps expressions such as 'a' || :ids IS
// NULL from being mistaken for standalone slice tests.
func (b *builder) detectSliceNullTests() {
	parameters := b.input.Query.Parameters
	candidates := make(map[int][]int)
	for index := range b.occurrences {
		current := &b.occurrences[index]
		if !parameters[current.parameter].IsSlice || current.operator.Known() {
			continue
		}
		if _, _, matched := sliceNullTestSpan(b.tokens, current.span); matched {
			number := parameters[current.parameter].Number
			candidates[number] = append(candidates[number], index)
		}
	}
	if len(candidates) == 0 {
		return
	}
	parsed := bareNullTests(b.input.Analysis)
	for number, positions := range candidates {
		if parsed[number] != len(positions) {
			continue
		}
		for _, position := range positions {
			current := &b.occurrences[position]
			current.nullTest, current.nullNegated, _ = sliceNullTestSpan(b.tokens, current.span)
		}
	}
}

// occurrenceOf reads one placeholder span, which gives where it is, the form it is
// written in, and the list it is the sole element of.
//
// Takes placeholder (ast.PlaceholderSpan) which is the span the dialect recorded.
//
// Returns occurrence which describes the placeholder, not yet matched.
// Returns bool which is false when the placeholder lies outside Input.SQL.
func (b *builder) occurrenceOf(placeholder ast.PlaceholderSpan) (occurrence, bool) {
	current := occurrence{
		sigil:       dialect.PlaceholderSigil{},
		span:        b.absolute(placeholder.Span),
		typeSpan:    b.absolute(placeholder.Type),
		operator:    b.absolute(placeholder.List.Operator),
		list:        b.absolute(placeholder.List.List),
		nullTest:    ast.Span{},
		parameter:   unmatched,
		number:      placeholder.Number,
		negated:     placeholder.List.Negated,
		nullNegated: false,
	}
	if !current.span.Known() || current.span.End > len(b.input.SQL) || current.list.End > len(b.input.SQL) ||
		current.typeSpan.End > len(b.input.SQL) {
		return current, false
	}
	text := b.input.SQL[current.span.Start:current.span.End]
	reading, read := b.input.Info.Placeholders.Read(text)
	switch {
	case read:
		current.sigil = reading.Sigil
		current.number = cmpOr(current.number, reading.Number)
	case placeholder.Name != "":
		current.sigil.Kind = dialect.PlaceholderNamed
	default:
		current.sigil.Kind = dialect.PlaceholderNumbered
	}
	return current, true
}

// checkCoverage reports, as a broken invariant, a placeholder token of the statement the
// dialect did not locate, which the template would leave as text unbound.
//
// Returns bool which is false when such a token exists.
func (b *builder) checkCoverage() bool {
	located := make(map[ast.Span]bool, len(b.occurrences))
	for index := range b.occurrences {
		located[b.occurrences[index].span] = true
	}
	for _, token := range b.tokens {
		span := ast.Span{Start: token.Start, End: token.End}
		if token.Kind == sqllex.KindParameter && !located[span] {
			b.report(diag.CodeInternalNilGuard, span, "the dialect did not locate the placeholder %s", token.Raw)
			return false
		}
	}
	return true
}

// checkPrecedingStatements reports, once for each statement before the query's own, the
// placeholders it holds, which the generated code binds no value to. Each report names
// the first of them and how many more there are.
func (b *builder) checkPrecedingStatements() {
	statements := b.input.Statements
	for _, statement := range statements[:len(statements)-1] {
		var first sqllex.Token
		count := 0
		for _, token := range b.significantTokens(statement) {
			if token.Kind != sqllex.KindParameter {
				continue
			}
			if count == 0 {
				first = token
			}
			count++
		}
		b.reportPrecedingPlaceholders(first, count)
	}
}

// reportPrecedingPlaceholders reports the placeholders of a statement before the query's
// own, at the first of them.
//
// Takes first (sqllex.Token) which is the statement's first placeholder.
// Takes count (int) which is how many placeholders the statement holds.
func (b *builder) reportPrecedingPlaceholders(first sqllex.Token, count int) {
	const advice = ", which the generated code binds no value to; bind parameters only in the query's statement"
	span := ast.Span{Start: first.Start, End: first.End}
	switch count {
	case 0:
	case 1:
		b.report(diag.CodeParametersBeforeStatement, span, "the placeholder %s is in a statement before the query's own"+advice, first.Raw)
	default:
		b.report(diag.CodeParametersBeforeStatement, span, "the placeholder %s and %d more are in a statement before the query's own"+advice,
			first.Raw, count-1)
	}
}

// checkParameterShapes reports, once per parameter, a placeholder whose parameter's
// qualities do not fit where it is written, and each parameter in the ORDER BY a sortable
// query replaces.
func (b *builder) checkParameterShapes() {
	reported := make(map[int]bool)
	for index := range b.occurrences {
		current := &b.occurrences[index]
		if !reported[current.parameter] && b.checkShape(current) {
			reported[current.parameter] = true
		}
	}
	b.checkSortableOrderBy()
}

// checkShape reports slice and optional placeholders used in unsupported SQL shapes.
//
// A slice cannot have array elements and must appear alone in an IN list or null test. An
// optional placeholder with an explicit type must be able to hold NULL.
//
// Takes current (*occurrence) which describes the matched placeholder.
//
// Returns bool which is true when a problem was reported.
func (b *builder) checkShape(current *occurrence) bool {
	parameter := &b.input.Query.Parameters[current.parameter]
	text := b.input.SQL[current.span.Start:current.span.End]
	switch {
	case parameter.IsSlice && parameter.SQLType.Category == sqlmodel.TypeCategoryArray:
		b.report(diag.CodeSliceParameterShape, current.span,
			"parameter %q is kind: slice, but its type %s is an array already, so each element would be a list; bind the array "+
				"as one value without kind: slice", parameter.Name, typeName(parameter.SQLType))
	case parameter.IsSlice && !current.operator.Known() && !current.nullTest.Known():
		b.report(diag.CodeSliceParameterShape, current.span,
			"parameter %q is kind: slice, but its placeholder %s is not the only element of an IN list, so the slice's elements "+
				"have nowhere to go; write it alone in the list, as in IN (%s)", parameter.Name, text, text)
	case parameter.IsOptional && current.sigil.TypeSeparator != "" && current.typeSpan.Known() && !parameter.SQLType.Nullable:
		b.report(diag.CodeOptionalNotNullable, current.span,
			"parameter %q is optional: true, but its placeholder %s gives it the type %s, which cannot hold NULL, so a nil "+
				"value matches no row; give the placeholder a type that holds NULL", parameter.Name, text,
			b.input.SQL[current.typeSpan.Start:current.typeSpan.End])
	default:
		return false
	}
	return true
}

// checkSortableOrderBy reports each parameter other than the sortable one written in the
// ORDER BY of a sortable query, which the generated code drops with the clause it
// replaces.
func (b *builder) checkSortableOrderBy() {
	orderBy := b.absolute(b.spans.OrderBy)
	if !orderBy.Known() || !hasSortable(b.input.Query.Parameters) {
		return
	}
	for index := range b.occurrences {
		current := &b.occurrences[index]
		parameter := &b.input.Query.Parameters[current.parameter]
		if parameter.Kind != sqlmodel.ParameterDirectiveSortable && orderBy.Contains(current.span) {
			b.report(diag.CodeSortableOrderByParameter, current.span,
				"parameter %q is in the ORDER BY of a sortable query, which the generated code replaces with the caller's "+
					"ordering, so it would never be bound; move it out of the ORDER BY", parameter.Name)
		}
	}
}

// hasSortable reports whether a query has a sortable parameter.
//
// Takes parameters ([]sqlmodel.QueryParameter) which are the query's parameters.
//
// Returns bool which is true when one is sortable.
func hasSortable(parameters []sqlmodel.QueryParameter) bool {
	for index := range parameters {
		if parameters[index].Kind == sqlmodel.ParameterDirectiveSortable {
			return true
		}
	}
	return false
}

// typeName returns how a message names a type, by its name in the engine, or by its
// category when it has none.
//
// Takes sqlType (sqlmodel.SQLType) which is the type.
//
// Returns string which is the name.
func typeName(sqlType sqlmodel.SQLType) string {
	if sqlType.EngineName != "" {
		return sqlType.EngineName
	}
	return sqlType.Category.String()
}

// cmpOr returns the first of two numbers that is positive.
//
// Takes preferred (int) which is returned when positive.
// Takes fallback (int) which is returned otherwise.
//
// Returns int which is the number.
func cmpOr(preferred, fallback int) int {
	if preferred > 0 {
		return preferred
	}
	return fallback
}

// sliceNullTestSpan locates IS NULL, IS NOT NULL, ISNULL or NOTNULL after a placeholder.
//
// The placeholder may have one pair of parentheses around it. The parentheses must
// enclose an expression outside a call's argument list.
//
// Takes tokens ([]sqllex.Token) which are the statement's significant tokens.
// Takes span (ast.Span) which is the placeholder's span in Input.SQL.
//
// Returns ast.Span which covers the whole test, or is zero if no test was found.
// Returns bool which is true for IS NOT NULL or NOTNULL.
// Returns bool which reports whether a null test was found.
func sliceNullTestSpan(tokens []sqllex.Token, span ast.Span) (nullSpan ast.Span, negated, matched bool) {
	position := slices.IndexFunc(tokens, func(token sqllex.Token) bool { return token.Start == span.Start && token.End == span.End })
	if position < 0 {
		return ast.Span{}, false, false
	}
	start := span.Start
	next := position + 1
	if position > 0 && next < len(tokens) && tokens[position-1].Raw == "(" && tokens[next].Raw == ")" {
		if position > 1 && callsBracket(tokens[position-2]) {
			return ast.Span{}, false, false
		}
		start = tokens[position-1].Start
		next++
	}
	if next >= len(tokens) {
		return ast.Span{}, false, false
	}
	switch {
	case tokens[next].IsWord("ISNULL"):
		return ast.Span{Start: start, End: tokens[next].End}, false, true
	case tokens[next].IsWord("NOTNULL"):
		return ast.Span{Start: start, End: tokens[next].End}, true, true
	case tokens[next].IsWord("IS"):
		if next+1 < len(tokens) && tokens[next+1].IsWord("NULL") {
			return ast.Span{Start: start, End: tokens[next+1].End}, false, true
		}
		if next+2 < len(tokens) && tokens[next+1].IsWord("NOT") && tokens[next+2].IsWord("NULL") {
			return ast.Span{Start: start, End: tokens[next+2].End}, true, true
		}
	}
	return ast.Span{}, false, false
}

// predicateOpeners lists words that can introduce a parenthesised expression.
var predicateOpeners = []string{"WHERE", "AND", "OR", "NOT", "ON", "HAVING", "WHEN", "THEN", "ELSE", "SELECT", "RETURNING", "CASE", "QUALIFY", "PREWHERE"}

// callsBracket recognises tokens that make an opening parenthesis start a call.
//
// Takes before (sqllex.Token) which immediately precedes the opening parenthesis.
//
// Returns bool which is true when the bracket belongs to a call.
func callsBracket(before sqllex.Token) bool {
	switch before.Kind {
	case sqllex.KindQuotedIdentifier:
		return true
	case sqllex.KindWord:
		return !slices.ContainsFunc(predicateOpeners, before.IsWord)
	default:
		return false
	}
}
