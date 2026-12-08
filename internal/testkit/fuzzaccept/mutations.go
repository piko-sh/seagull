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
)

// operator is one kind of grammar mutation.
type operator struct {
	// sites lists the token indexes the mutation can apply at for a choice.
	sites func(tokens []token, choice int) []int

	// apply mutates the tokens at one site.
	apply func(tokens []token, site, choice int) []token

	// name identifies the mutation in a report.
	name string

	// choices counts the variants of the mutation.
	choices int
}

// starQueryLength counts the tokens of SELECT * FROM name.
const starQueryLength = 4

// strayWords lists the words a stray-word mutation inserts.
var strayWords = []string{
	"garbage", "SELECT", "ON", "AS", "WHERE", "SET", "VALUES", "TABLE", "DEFAULT", "INTO", "FROM", "SETTINGS",
	"RETURNING", "CONFLICT", "z", "1",
}

// droppedKeywords lists the keywords a dropped-keyword mutation removes.
var droppedKeywords = []string{"INTO", "AS", "FROM", "VALUES"}

// operators lists the mutations in a fixed order, so a saved input keeps its meaning.
//
// A new mutation goes at the end.
var operators = []operator{
	{name: "drop comma", choices: 1, sites: punctuationSites(","), apply: removeOne},
	{name: "double comma", choices: 1, sites: punctuationSites(","), apply: doubleComma},
	{name: "drop parenthesis", choices: 2, sites: parenthesisSites, apply: removeOne},
	{name: "add parenthesis", choices: 2, sites: parenthesisGaps, apply: addParenthesis},
	{name: "drop keyword", choices: len(droppedKeywords), sites: keywordSites, apply: removeOne},
	{name: "swap insert source", choices: len(insertSources), sites: insertSite, apply: swapInsertSource},
	{name: "column list", choices: 2, sites: columnListSites, apply: changeColumnList},
	{name: "values rows", choices: valuesChoices, sites: valuesSites, apply: changeValuesRows},
	{name: "stray word", choices: len(strayWords), sites: statementEnds, apply: addStrayWord},
	{name: "add alias", choices: 2, sites: tableReferenceEnds, apply: addAlias},
	{name: "remove alias", choices: 1, sites: aliasSites, apply: removeAlias},
	{name: "add placeholder", choices: 2, sites: literalSites, apply: addPlaceholder},
	{name: "remove placeholder", choices: 1, sites: placeholderSites, apply: removePlaceholder},
	{name: "conflict clause", choices: len(conflictClauses), sites: insertSite, apply: replaceConflictClause},
	{name: "drop conflict word", choices: 1, sites: conflictWordSites, apply: removeOne},
	{name: "table shorthand", choices: 1, sites: shorthandSites, apply: swapShorthand},
}

// punctuationSites lists the indexes of one punctuation mark.
//
// Takes mark (string) which is the mark.
//
// Returns func([]token, int) []int which finds the sites.
func punctuationSites(mark string) func([]token, int) []int {
	return func(tokens []token, _ int) []int {
		return indexesOf(tokens, func(next token) bool { return next.kind == tokenPunctuation && next.text == mark })
	}
}

// parenthesisSites lists the opening or closing parentheses.
//
// Takes tokens ([]token) which is the statement.
// Takes choice (int) which selects opening (0) or closing (1) parentheses.
//
// Returns []int which holds their indexes.
func parenthesisSites(tokens []token, choice int) []int {
	return punctuationSites(parenthesis(choice))(tokens, choice)
}

// parenthesis spells the opening or closing parenthesis.
//
// Takes choice (int) which selects opening (0) or closing (1).
//
// Returns string which is the mark.
func parenthesis(choice int) string {
	if choice == 0 {
		return "("
	}
	return ")"
}

// keywordSites lists the occurrences of one dropped keyword.
//
// Takes tokens ([]token) which is the statement.
// Takes choice (int) which selects the keyword.
//
// Returns []int which holds their indexes.
func keywordSites(tokens []token, choice int) []int {
	keyword := droppedKeywords[choice]
	return indexesOf(tokens, func(next token) bool { return next.kind == tokenWord && next.is(keyword) })
}

// statementEnds lists the start and the end of a statement, where a stray word goes.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds zero and the length.
func statementEnds(tokens []token, _ int) []int {
	return []int{0, len(tokens)}
}

// parenthesisGaps lists the places a parenthesis can be added: the ends of the statement,
// before each opening parenthesis and after each closing one.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds the insertion indexes.
func parenthesisGaps(tokens []token, _ int) []int {
	gaps := []int{0}
	for index, next := range tokens {
		switch {
		case next.is("("):
			gaps = append(gaps, index)
		case next.is(")"):
			gaps = append(gaps, index+1)
		}
	}
	return append(gaps, len(tokens))
}

// indexesOf lists the indexes of matching tokens.
//
// Takes tokens ([]token) which is the statement.
// Takes matches (func(token) bool) which selects tokens.
//
// Returns []int which holds their indexes.
func indexesOf(tokens []token, matches func(token) bool) []int {
	var indexes []int
	for index, next := range tokens {
		if matches(next) {
			indexes = append(indexes, index)
		}
	}
	return indexes
}

// removeOne removes the token at a site.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the token's index.
//
// Returns []token which lacks it.
func removeOne(tokens []token, site, _ int) []token {
	return slices.Delete(tokens, site, site+1)
}

// doubleComma inserts a second comma after a comma.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the comma's index.
//
// Returns []token which holds two commas there.
func doubleComma(tokens []token, site, _ int) []token {
	return slices.Insert(tokens, site+1, punctuation(",", false))
}

// addParenthesis inserts an opening or closing parenthesis.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the insertion index.
// Takes choice (int) which selects opening (0) or closing (1).
//
// Returns []token which holds the parenthesis.
func addParenthesis(tokens []token, site, choice int) []token {
	return slices.Insert(tokens, site, punctuation(parenthesis(choice), choice == 0))
}

// addStrayWord inserts a stray keyword or identifier.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the insertion index.
// Takes choice (int) which selects the word.
//
// Returns []token which holds the word.
func addStrayWord(tokens []token, site, choice int) []token {
	return slices.Insert(tokens, site, word(strayWords[choice]))
}

// literalSites lists the integer (choice 0) or string (choice 1) literals.
//
// Takes tokens ([]token) which is the statement.
// Takes choice (int) which selects the literal kind.
//
// Returns []int which holds their indexes.
func literalSites(tokens []token, choice int) []int {
	kind := tokenNumber
	if choice == 1 {
		kind = tokenString
	}
	return indexesOf(tokens, func(next token) bool { return next.kind == kind })
}

// addPlaceholder replaces a literal with a parameter of its kind.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the literal's index.
// Takes choice (int) which is one for a string literal.
//
// Returns []token which holds the parameter.
func addPlaceholder(tokens []token, site, choice int) []token {
	tokens[site] = token{text: "", kind: tokenPlaceholder, spaced: tokens[site].spaced, textual: choice == 1}
	return tokens
}

// placeholderSites lists the parameters.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds their indexes.
func placeholderSites(tokens []token, _ int) []int {
	return indexesOf(tokens, func(next token) bool { return next.kind == tokenPlaceholder })
}

// removePlaceholder replaces a parameter with a literal of its kind.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the parameter's index.
//
// Returns []token which holds the literal.
func removePlaceholder(tokens []token, site, _ int) []token {
	literal := token{text: "1", kind: tokenNumber, spaced: tokens[site].spaced, textual: false}
	if tokens[site].textual {
		literal = token{text: "'x'", kind: tokenString, spaced: tokens[site].spaced, textual: false}
	}
	tokens[site] = literal
	return tokens
}

// shorthandSites lists each SELECT * FROM name and each TABLE name query.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []int which holds the index of each form's first token.
func shorthandSites(tokens []token, _ int) []int {
	var sites []int
	for index := range tokens {
		if selectsStar(tokens, index) || tableQuery(tokens, index) {
			sites = append(sites, index)
		}
	}
	return sites
}

// selectsStar reports whether SELECT * FROM name starts at an index.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the candidate SELECT.
//
// Returns bool which is true for the form.
func selectsStar(tokens []token, index int) bool {
	last := index + starQueryLength - 1
	return last < len(tokens) && tokens[index].is("SELECT") && tokens[index+1].is("*") && tokens[index+2].is("FROM") &&
		tokens[last].kind == tokenWord
}

// tableQuery reports whether a TABLE name query starts at an index.
//
// Takes tokens ([]token) which is the statement.
// Takes index (int) which is the candidate TABLE.
//
// Returns bool which is false for the TABLE of CREATE TABLE and INSERT INTO TABLE.
func tableQuery(tokens []token, index int) bool {
	if index+1 >= len(tokens) || !tokens[index].is("TABLE") || tokens[index+1].kind != tokenWord {
		return false
	}
	return index == 0 || (!tokens[index-1].is("CREATE") && !tokens[index-1].is("INTO"))
}

// swapShorthand turns SELECT * FROM name into TABLE name, and back.
//
// Takes tokens ([]token) which is the statement.
// Takes site (int) which is the form's first token.
//
// Returns []token which holds the other form.
func swapShorthand(tokens []token, site, _ int) []token {
	if selectsStar(tokens, site) {
		replacement := []token{word("TABLE"), tokens[site+starQueryLength-1]}
		replacement[0].spaced = tokens[site].spaced
		return slices.Replace(tokens, site, site+starQueryLength, replacement...)
	}
	replacement := []token{word("SELECT"), punctuation("*", true), word("FROM"), tokens[site+1]}
	replacement[0].spaced = tokens[site].spaced
	return slices.Replace(tokens, site, site+2, replacement...)
}
