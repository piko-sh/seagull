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

package fuzzaccept

import (
	"slices"
	"strings"
)

const (
	// valuesEmpty leaves VALUES without rows.
	valuesEmpty = iota

	// valuesEmptyRow replaces the rows with one empty row.
	valuesEmptyRow

	// valuesTrailingComma adds a comma after the last row.
	valuesTrailingComma

	// valuesNoSeparator removes the commas between rows.
	valuesNoSeparator

	// valuesChoices counts the VALUES mutations.
	valuesChoices
)

const (
	// openingParenthesis opens a list or a subquery.
	openingParenthesis = "("

	// keywordAS is the AS keyword.
	keywordAS = "AS"
)

// insertSources lists the INSERT sources a swap writes, each a function of the target's
// columns.
var insertSources = []func(columns []string) string{
	func(columns []string) string { return "VALUES (" + rowValues(columns) + ")" },
	func(columns []string) string {
		return "SELECT " + projection(columns, "a.") + " FROM a JOIN b ON b.a_id = a.id"
	},
	func(columns []string) string { return "TABLE " + tableOfWidth(len(columns)) },
	func(columns []string) string { return "(SELECT " + projection(columns, "a.") + " FROM a)" },
	func([]string) string { return "DEFAULT VALUES" },
	func([]string) string { return "" },
	func([]string) string { return "VALUES" },
	func([]string) string { return "VALUES ()" },
	func(columns []string) string {
		return "WITH x AS (SELECT a.id, a.v FROM a) SELECT " + projection(columns, "x.") + " FROM x"
	},
	func(columns []string) string { return "FORMAT Values (" + rowValues(columns) + ")" },
	func(columns []string) string {
		return "VALUES (" + rowValues(columns) + "), (" + rowValues(columns) + ")"
	},
	func(columns []string) string {
		return "SELECT " + projection(columns, "a.") + " FROM a WHERE a.id = " + integerMarker
	},
}

// conflictClauses lists the ON CONFLICT and ON DUPLICATE KEY clauses a mutation writes
// after the INSERT source.
var conflictClauses = []string{
	"ON CONFLICT DO NOTHING",
	"ON CONFLICT (id) DO NOTHING",
	"ON CONFLICT (id) DO UPDATE SET v = excluded.v",
	"ON CONFLICT (id) DO UPDATE SET v = excluded.v WHERE excluded.id IN (SELECT k.id FROM k)",
	"ON CONFLICT (id) DO UPDATE SET v = (SELECT a.v FROM a WHERE a.id = excluded.id)",
	"ON DUPLICATE KEY UPDATE v = VALUES(v)",
	"AS new ON DUPLICATE KEY UPDATE v = new.v",
	"AS new ON DUPLICATE KEY UPDATE v = (SELECT a.v FROM a WHERE a.id = new.id)",
	"ON CONFLICT",
	"ON",
	"ON DUPLICATE KEY UPDATE",
	"ON CONFLICT DO UPDATE SET v = excluded.v",
	"ON CONFLICT (id) DO UPDATE SET v = c.v",
	"ON CONFLICT (nope) DO NOTHING",
	"",
}

// conflictWords lists the words a dropped-conflict-word mutation removes from the clause.
var conflictWords = []string{"ON", "CONFLICT", "DO", "NOTHING", "UPDATE", "SET", "DUPLICATE", "KEY", "WHERE", keywordAS}

// insertTargetStoppers lists the words that end an INSERT target rather than alias it.
var insertTargetStoppers = []string{
	"VALUES", "SELECT", "TABLE", "DEFAULT", "WITH", "FORMAT", "SETTINGS", "ON", "RETURNING", "SET", "PARTITION",
}

// aliasStoppers lists the words that follow a table reference without aliasing it.
var aliasStoppers = []string{
	"SET", "WHERE", "VALUES", "SELECT", "ON", "JOIN", "LEFT", "RIGHT", "INNER", "FULL", "CROSS", "NATURAL", "USING",
	"RETURNING", "ORDER", "GROUP", "LIMIT", "UNION", "EXCEPT", "INTERSECT", "WINDOW", "SETTINGS", "FORMAT", "TABLE",
	"DEFAULT", keywordAS, "WITH", "HAVING", "OFFSET", "FETCH", "FOR", "ENGINE",
}

// referenceStarters lists the words a table reference follows.
var referenceStarters = []string{"FROM", "JOIN", "INTO", "UPDATE", "USING"}

// insertParts locates the clauses of an INSERT statement.
type insertParts struct {
	// target names the target table.
	target string

	// columns holds the column list's names, or nil without a list.
	columns []string

	// targetEnd is the index after the target name and its alias.
	targetEnd int

	// columnsOpen is the column list's opening parenthesis, or -1.
	columnsOpen int

	// columnsClose is the column list's closing parenthesis, or -1.
	columnsClose int

	// source is the first token of the source.
	source int

	// sourceEnd is the index after the source.
	sourceEnd int

	// tailEnd is the index after the conflict clause, where RETURNING or the end starts.
	tailEnd int
}

// readColumnList records the column list that starts at an index, if there is one.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the index after the target.
//
// Returns int which is the index after the list.
func (parts *insertParts) readColumnList(tokens []token, index int) int {
	if index >= len(tokens) || !tokens[index].is(openingParenthesis) || startsQuery(tokens, index+1) {
		return index
	}
	closing := matchingParenthesis(tokens, index)
	parts.columnsOpen, parts.columnsClose = index, closing
	parts.columns = []string{}
	for _, next := range tokens[index+1 : closing] {
		if next.kind == tokenWord {
			parts.columns = append(parts.columns, strings.ToLower(next.text))
		}
	}
	return min(closing+1, len(tokens))
}

// targetColumns lists the columns a source must fill.
//
// Returns []string which holds the column list, or the target table's columns.
func (parts *insertParts) targetColumns() []string {
	if parts.columns != nil {
		return parts.columns
	}
	if columns, known := schemaTables[parts.target]; known {
		return columns
	}
	return schemaTables["c"]
}

// skipQualifiedName steps over a name and its qualifiers.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the name's first token.
//
// Returns int which is the index after the name.
func skipQualifiedName(tokens []token, index int) int {
	index++
	for index+1 < len(tokens) && tokens[index].is(".") && tokens[index+1].kind == tokenWord {
		index += 2
	}
	return index
}

// skipInsertAlias steps over the alias of an INSERT target.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the index after the target name.
//
// Returns int which is the index after the alias.
func skipInsertAlias(tokens []token, index int) int {
	if index+1 < len(tokens) && tokens[index].is(keywordAS) && tokens[index+1].kind == tokenWord {
		return index + 2
	}
	if index < len(tokens) && tokens[index].kind == tokenWord && !isOneOf(tokens[index], insertTargetStoppers) {
		return index + 1
	}
	return index
}

// skipSettings steps over a ClickHouse SETTINGS clause before the source.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the index after the column list.
//
// Returns int which is the source's first token.
func skipSettings(tokens []token, index int) int {
	if index >= len(tokens) || !tokens[index].is("SETTINGS") {
		return index
	}
	return topLevelIndex(tokens, index, func(next token) bool {
		return isOneOf(next, []string{"VALUES", "SELECT", "WITH", "FORMAT", openingParenthesis})
	})
}

// startsQuery reports whether a query starts at an index.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the candidate start.
//
// Returns bool which is true for SELECT, WITH, TABLE, VALUES or a parenthesis.
func startsQuery(tokens []token, index int) bool {
	return index < len(tokens) && isOneOf(tokens[index], []string{"SELECT", "WITH", "TABLE", "VALUES", openingParenthesis})
}

// sourceEnd finds where an INSERT source ends: at a conflict clause, a row alias,
// RETURNING or the end.
//
// Takes tokens ([]token) which is the statement.
// Takes start (int) which is the source's first token.
//
// Returns int which is the index after the source.
func sourceEnd(tokens []token, start int) int {
	return topLevelIndex(tokens, start, func(token) bool { return false }, func(index int) bool {
		return startsConflict(tokens, index) || tokens[index].is("RETURNING") || startsRowAlias(tokens, index)
	})
}

// startsConflict reports whether ON CONFLICT or ON DUPLICATE starts at an index.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the candidate ON.
//
// Returns bool which is true for either clause.
func startsConflict(tokens []token, index int) bool {
	return index+1 < len(tokens) && tokens[index].is("ON") && (tokens[index+1].is("CONFLICT") || tokens[index+1].is("DUPLICATE"))
}

// startsRowAlias reports whether a row alias and ON DUPLICATE start at an index.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the candidate AS.
//
// Returns bool which is true for AS name ON.
func startsRowAlias(tokens []token, index int) bool {
	return index+2 < len(tokens) && tokens[index].is(keywordAS) && tokens[index+1].kind == tokenWord && tokens[index+2].is("ON")
}

// topLevelIndex finds the first token outside parentheses that matches, from an index.
//
// Takes tokens ([]token) which is the statement.
// Takes start (int) which is where the search starts.
// Takes matches (func(token) bool) which selects a token.
// Takes positions (...func(int) bool) which select a token by its index instead.
//
// Returns int which is the match's index, or the length.
func topLevelIndex(tokens []token, start int, matches func(token) bool, positions ...func(int) bool) int {
	depth := 0
	for index := start; index < len(tokens); index++ {
		if depth == 0 && (matches(tokens[index]) || anyPosition(positions, index)) {
			return index
		}
		depth = nextDepth(depth, tokens[index])
	}
	return len(tokens)
}

// anyPosition reports whether any position test matches an index.
//
// Takes positions ([]func(int) bool) which are the tests.
// Takes index (int) which is the index.
//
// Returns bool which is true when one matches.
func anyPosition(positions []func(int) bool, index int) bool {
	for _, position := range positions {
		if position(index) {
			return true
		}
	}
	return false
}

// nextDepth tracks the parenthesis depth after a token.
//
// Takes depth (int) which is the depth before it.
// Takes next (token) which is the token.
//
// Returns int which is the depth after it, never below zero.
func nextDepth(depth int, next token) int {
	switch {
	case next.is(openingParenthesis):
		return depth + 1
	case next.is(")") && depth > 0:
		return depth - 1
	default:
		return depth
	}
}

// matchingParenthesis finds the parenthesis that closes one.
//
// Takes tokens ([]token) which is the statement.
// Takes open (int) which is the opening parenthesis.
//
// Returns int which is the closing parenthesis, or the length when it is missing.
func matchingParenthesis(tokens []token, open int) int {
	depth := 0
	for index := open; index < len(tokens); index++ {
		depth = nextDepth(depth, tokens[index])
		if depth == 0 {
			return index
		}
	}
	return len(tokens)
}

// isOneOf reports whether a token is one of some keywords or marks.
//
// Takes next (token) which is the token.
// Takes words ([]string) which are the keywords or marks.
//
// Returns bool which is true on a match.
func isOneOf(next token, words []string) bool {
	return slices.ContainsFunc(words, next.is)
}

// rowValues writes a row of literals for some columns.
//
// Takes columns ([]string) which are the columns.
//
// Returns string which holds one literal per column.
func rowValues(columns []string) string {
	values := make([]string, 0, len(columns))
	for _, column := range columns {
		if column == "v" {
			values = append(values, "'x'")
			continue
		}
		values = append(values, "1")
	}
	return strings.Join(values, ", ")
}

// projection writes a select list for some columns.
//
// Takes columns ([]string) which are the columns.
// Takes qualifier (string) which prefixes each column.
//
// Returns string which reads one column of a matching type per column.
func projection(columns []string, qualifier string) string {
	items := make([]string, 0, len(columns))
	for _, column := range columns {
		if column == "v" {
			items = append(items, qualifier+"v")
			continue
		}
		items = append(items, qualifier+"id")
	}
	if len(items) == 0 {
		return qualifier + "id"
	}
	return strings.Join(items, ", ")
}

// tableOfWidth names a table with a number of columns.
//
// Takes width (int) which is the number of columns.
//
// Returns string which names the table.
func tableOfWidth(width int) string {
	if width == 1 {
		return "k"
	}
	return "a"
}

// insertSite gives one site for an INSERT statement.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds zero for an INSERT, or nothing.
func insertSite(tokens []token, _ int) []int {
	if _, found := findInsert(tokens); found {
		return []int{0}
	}
	return nil
}

// spliced replaces a range of tokens with a fragment.
//
// Takes tokens ([]token) which is the statement.
// Takes start (int) which is the range's first index.
// Takes end (int) which is the index after the range.
// Takes fragment (string) which is the replacement text.
//
// Returns []token which holds the replacement.
func spliced(tokens []token, start, end int, fragment string) []token {
	replacement := tokenise(fragment)
	if len(replacement) > 0 {
		replacement[0].spaced = true
	}
	return slices.Replace(tokens, start, end, replacement...)
}

// swapInsertSource replaces the INSERT source.
//
// Takes tokens ([]token) which is the statement.
// Takes choice (int) which selects the source.
//
// Returns []token which holds the new source, or the tokens unchanged for another
// statement.
func swapInsertSource(tokens []token, _, choice int) []token {
	parts, found := findInsert(tokens)
	if !found {
		return tokens
	}
	return spliced(tokens, parts.source, parts.sourceEnd, insertSources[choice](parts.targetColumns()))
}

// columnListSites gives a site where the column list can be emptied (choice 0) or removed
// (choice 1).
//
// Takes tokens ([]token) which is the statement.
// Takes choice (int) which selects the mutation.
//
// Returns []int which holds zero when the mutation applies.
func columnListSites(tokens []token, choice int) []int {
	parts, found := findInsert(tokens)
	if !found || (choice == 1 && parts.columnsOpen < 0) {
		return nil
	}
	return []int{0}
}

// changeColumnList empties or removes the column list, or adds an empty one.
//
// Takes tokens ([]token) which is the statement.
// Takes choice (int) which empties (0) or removes (1) the list.
//
// Returns []token which holds the changed list, or the tokens unchanged for another
// statement.
func changeColumnList(tokens []token, _, choice int) []token {
	parts, found := findInsert(tokens)
	switch {
	case !found:
		return tokens
	case parts.columnsOpen < 0:
		return spliced(tokens, parts.targetEnd, parts.targetEnd, "()")
	case choice == 0:
		return slices.Delete(tokens, parts.columnsOpen+1, parts.columnsClose)
	default:
		return slices.Delete(tokens, parts.columnsOpen, min(parts.columnsClose+1, len(tokens)))
	}
}

// valuesSites gives a site for an INSERT whose source is VALUES.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds zero when the source is VALUES.
func valuesSites(tokens []token, _ int) []int {
	parts, found := findInsert(tokens)
	if !found || parts.source >= len(tokens) || !tokens[parts.source].is("VALUES") {
		return nil
	}
	return []int{0}
}

// changeValuesRows empties the VALUES list or breaks its separators.
//
// Takes tokens ([]token) which is the statement.
// Takes choice (int) which selects the change.
//
// Returns []token which holds the changed rows, or the tokens unchanged for another
// statement.
func changeValuesRows(tokens []token, _, choice int) []token {
	parts, found := findInsert(tokens)
	if !found {
		return tokens
	}
	rows := parts.source + 1
	switch choice {
	case valuesEmpty:
		return slices.Delete(tokens, rows, parts.sourceEnd)
	case valuesEmptyRow:
		return spliced(tokens, rows, parts.sourceEnd, "()")
	case valuesTrailingComma:
		return slices.Insert(tokens, parts.sourceEnd, punctuation(",", false))
	case valuesNoSeparator:
		separators := topLevelCommas(tokens, rows, parts.sourceEnd)
		slices.Reverse(separators)
		for _, separator := range separators {
			tokens = slices.Delete(tokens, separator, separator+1)
		}
		return tokens
	default:
		return tokens
	}
}

// topLevelCommas lists the commas outside parentheses in a range.
//
// Takes tokens ([]token) which is the statement.
// Takes start (int) which is the range's first index.
// Takes end (int) which is the index after the range.
//
// Returns []int which holds the commas' indexes in order.
func topLevelCommas(tokens []token, start, end int) []int {
	var commas []int
	depth := 0
	for index := start; index < end; index++ {
		if depth == 0 && tokens[index].is(",") {
			commas = append(commas, index)
		}
		depth = nextDepth(depth, tokens[index])
	}
	return commas
}

// replaceConflictClause replaces whatever follows the INSERT source, up to RETURNING,
// with a conflict clause.
//
// Takes tokens ([]token) which is the statement.
// Takes choice (int) which selects the clause.
//
// Returns []token which holds the clause, or the tokens unchanged for another statement.
func replaceConflictClause(tokens []token, _, choice int) []token {
	parts, found := findInsert(tokens)
	if !found {
		return tokens
	}
	return spliced(tokens, parts.sourceEnd, parts.tailEnd, conflictClauses[choice])
}

// conflictWordSites lists the keywords of the conflict clause.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds their indexes.
func conflictWordSites(tokens []token, _ int) []int {
	parts, found := findInsert(tokens)
	if !found {
		return nil
	}
	var sites []int
	for index := parts.sourceEnd; index < parts.tailEnd; index++ {
		if tokens[index].kind == tokenWord && isOneOf(tokens[index], conflictWords) {
			sites = append(sites, index)
		}
	}
	return sites
}

// tableReferenceEnds lists the index after each table reference, where an alias goes.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds the indexes.
func tableReferenceEnds(tokens []token, _ int) []int {
	var ends []int
	for index := 1; index < len(tokens); index++ {
		if isOneOf(tokens[index-1], referenceStarters) && tokens[index].kind == tokenWord &&
			!isOneOf(tokens[index], []string{"TABLE", "SELECT", "WITH", "LATERAL", "ONLY"}) {
			ends = append(ends, skipQualifiedName(tokens, index))
		}
	}
	return ends
}

// addAlias adds an alias after a table reference, with AS (choice 0) or without.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the index after the reference.
// Takes choice (int) which selects the spelling.
//
// Returns []token which holds the alias.
func addAlias(tokens []token, site, choice int) []token {
	if choice == 0 {
		return slices.Insert(tokens, site, word(keywordAS), word("z"))
	}
	return slices.Insert(tokens, site, word("z"))
}

// aliasSites lists the aliases that follow table references.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds each alias's first token.
func aliasSites(tokens []token, _ int) []int {
	var sites []int
	for _, end := range tableReferenceEnds(tokens, 0) {
		if aliasLength(tokens, end) > 0 {
			sites = append(sites, end)
		}
	}
	return sites
}

// aliasLength counts the tokens of the alias at an index.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the index after a table reference.
//
// Returns int which is two for AS name, one for a bare name, or zero.
func aliasLength(tokens []token, index int) int {
	if index+1 < len(tokens) && tokens[index].is(keywordAS) && tokens[index+1].kind == tokenWord {
		return 2
	}
	if index < len(tokens) && tokens[index].kind == tokenWord && !isOneOf(tokens[index], aliasStoppers) {
		return 1
	}
	return 0
}

// removeAlias removes the alias after a table reference.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the alias's first token.
//
// Returns []token which lacks the alias.
func removeAlias(tokens []token, site, _ int) []token {
	return slices.Delete(tokens, site, site+aliasLength(tokens, site))
}

// findInsert locates the clauses of an INSERT statement.
//
// Takes tokens ([]token) which is the statement.
//
// Returns insertParts which locates the clauses.
// Returns bool which is false for another statement or an INSERT without a target.
func findInsert(tokens []token) (insertParts, bool) {
	parts := insertParts{target: "", columns: nil, targetEnd: 0, columnsOpen: -1, columnsClose: -1, source: 0, sourceEnd: 0, tailEnd: 0}
	if len(tokens) == 0 || !tokens[0].is("INSERT") {
		return parts, false
	}
	index := 1
	if index < len(tokens) && tokens[index].is("INTO") {
		index++
	}
	if index+1 < len(tokens) && tokens[index].is("TABLE") && tokens[index+1].kind == tokenWord {
		index++
	}
	if index >= len(tokens) || tokens[index].kind != tokenWord || isOneOf(tokens[index], insertTargetStoppers) {
		return parts, false
	}
	parts.target = strings.ToLower(tokens[index].text)
	index = skipInsertAlias(tokens, skipQualifiedName(tokens, index))
	parts.targetEnd = index
	index = parts.readColumnList(tokens, index)
	index = skipSettings(tokens, index)
	parts.source = index
	parts.sourceEnd = sourceEnd(tokens, index)
	parts.tailEnd = topLevelIndex(tokens, parts.sourceEnd, func(next token) bool { return next.is("RETURNING") })
	return parts, true
}
