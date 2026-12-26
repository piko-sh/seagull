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

package duckdb

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/sqlmodel"
)

// wordsAfterRelations lists the keywords that end a list of relations.
var wordsAfterRelations = []string{
	keywordSELECT, keywordWHERE, keywordON, keywordGROUP, keywordHAVING, keywordWINDOW, keywordQUALIFY,
	keywordORDER, keywordLIMIT, keywordOFFSET, keywordUNION, keywordEXCEPT, keywordINTERSECT,
}

// ArgumentReadingQuery returns the query of a table macro with a numbered placeholder
// where the body reads a parameter declared without a type.
//
// A scalar macro is left out, as it takes arguments of any type its body accepts.
//
// Takes function (*sqlmodel.Function) which is the macro.
//
// Returns string which is the query. The placeholder $1 stands for the first argument.
// Returns bool which is false for any other function, and for a body that reads no such
// parameter.
func (engine *Dialect) ArgumentReadingQuery(ctx context.Context, function *sqlmodel.Function) (string, bool) {
	if function == nil || !function.ReturnsSet || function.BodySQL == "" {
		return "", false
	}
	numbers := untypedParameterNumbers(function.Arguments)
	if len(numbers) == 0 {
		return "", false
	}
	statements, err := engine.lexStatements(ctx, function.BodySQL)
	if err != nil || len(statements) != 1 || statements[0].OverBudget {
		return "", false
	}
	tokens := statements[0].Tokens
	var query strings.Builder
	copied := 0
	names := bareNamePositions(tokens)
	for index := range tokens {
		number, isParameter := numbers[strings.ToLower(tokens[index].Value)]
		if !isParameter || names[index] || !readsMacroParameter(tokens, index) {
			continue
		}
		query.WriteString(function.BodySQL[copied:tokens[index].Start])
		query.WriteString("$" + strconv.Itoa(number))
		copied = tokens[index].End
	}
	if copied == 0 {
		return "", false
	}
	query.WriteString(function.BodySQL[copied:])
	return query.String(), true
}

// untypedParameterNumbers numbers the parameters declared without a type.
//
// Takes arguments ([]sqlmodel.FunctionArgument) which are the declared parameters.
//
// Returns map[string]int which maps a lower-cased name to its one-based position.
func untypedParameterNumbers(arguments []sqlmodel.FunctionArgument) map[string]int {
	numbers := make(map[string]int, len(arguments))
	for index := range arguments {
		if arguments[index].Name != "" && arguments[index].DeclaresNoType() {
			numbers[strings.ToLower(arguments[index].Name)] = index + 1
		}
	}
	return numbers
}

// readsMacroParameter reports whether a word that spells a parameter's name reads its
// value. A qualified name, a function's name, an argument's or field's name and an alias
// after AS do not.
//
// Takes tokens ([]token) which are the body's tokens.
// Takes index (int) which is the word's position.
//
// Returns bool which is true when the word reads the parameter.
func readsMacroParameter(tokens []token, index int) bool {
	if tokens[index].Kind != tokenIdentifier {
		return false
	}
	if index > 0 && (tokens[index-1].Kind == tokenDot || tokens[index-1].IsKeyword(tokenIdentifier, keywordAS)) {
		return false
	}
	if index+1 == len(tokens) {
		return true
	}
	following := tokens[index+1]
	return following.Kind != tokenDot && following.Kind != tokenLeftParen &&
		!slices.Contains([]string{":=", "=>", ":"}, following.Value)
}

// bodyLevel is what bareNamePositions knows of one level of parentheses.
type bodyLevel struct {
	// query reports a level that holds a query, so its FROM lists relations. The FROM of a
	// call such as extract(year FROM moment) lists none.
	query bool

	// names reports a list whose items open with a name, after FROM or USING.
	names bool
}

// bareNamePositions finds the words that name a relation or a join column. These are the
// names of common table expressions, the relation after FROM, JOIN and each comma of a
// FROM clause, and the columns of USING.
//
// Takes tokens ([]token) which are the body's tokens.
//
// Returns map[int]bool which holds the positions of such words.
func bareNamePositions(tokens []token) map[int]bool {
	positions := make(map[int]bool)
	levels := []bodyLevel{{query: true, names: false}}
	for index, current := range tokens {
		previous := tokens[max(index-1, 0)]
		level := &levels[len(levels)-1]
		switch {
		case current.Kind == tokenLeftParen:
			levels = append(levels, bodyLevel{query: false, names: previous.IsKeyword(tokenIdentifier, keywordUSING)})
		case current.Kind == tokenRightParen:
			levels = levels[:max(len(levels)-1, 1)]
		case current.Kind != tokenIdentifier:
		case opensRelations(current, previous, level.query):
			level.query, level.names = true, true
		case slices.ContainsFunc(wordsAfterRelations, func(word string) bool { return current.IsKeyword(tokenIdentifier, word) }):
			level.query, level.names = level.query || current.IsKeyword(tokenIdentifier, keywordSELECT), false
		case level.names && opensItem(previous), namesCTE(tokens, index):
			positions[index] = true
		}
	}
	return positions
}

// opensRelations reports whether a word is a FROM or JOIN that relations follow.
//
// Takes current (token) which is the word.
// Takes previous (token) which is the token before it.
// Takes query (bool) which reports whether the word stands in a query's own parentheses.
//
// Returns bool which is true for such a word.
func opensRelations(current, previous token, query bool) bool {
	if current.IsKeyword(tokenIdentifier, keywordJOIN) {
		return true
	}
	return current.IsKeyword(tokenIdentifier, keywordFROM) && !previous.IsKeyword(tokenIdentifier, "DISTINCT") &&
		(query || previous.Kind == tokenLeftParen)
}

// opensItem reports whether the token before a word makes it the first of a list's item.
//
// Takes previous (token) which is the token before the word.
//
// Returns bool which is true after a comma, an opening parenthesis, FROM or JOIN.
func opensItem(previous token) bool {
	return previous.Kind == tokenComma || previous.Kind == tokenLeftParen ||
		previous.IsKeyword(tokenIdentifier, keywordFROM) || previous.IsKeyword(tokenIdentifier, keywordJOIN)
}

// namesCTE reports whether the word at a position names a common table expression, which
// AS and a parenthesis follow.
//
// Takes tokens ([]token) which are the body's tokens.
// Takes index (int) which is the word's position.
//
// Returns bool which is true for such a name.
func namesCTE(tokens []token, index int) bool {
	const bodyOffset = 2
	return index+bodyOffset < len(tokens) && tokens[index+1].IsKeyword(tokenIdentifier, keywordAS) &&
		tokens[index+bodyOffset].Kind == tokenLeftParen
}
