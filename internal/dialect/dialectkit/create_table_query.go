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

package dialectkit

// CreateTableQueryStart finds where the query of a CREATE TABLE ... AS statement begins.
//
// The search starts after the TABLE keyword and skips parenthesised groups, such as a
// column list, so only a top-level AS counts. Engines that let the query follow the table
// with no AS, as MySQL does, pass bareQuery true, and a top-level SELECT or WITH then
// begins the query.
//
// Takes tokens ([]Token[K]) which are the statement's tokens. A statement that does not
// open with CREATE creates no table.
// Takes word (K) which is the kind of the engine's word tokens.
// Takes open (K) which is the kind of the engine's opening parenthesis.
// Takes closing (K) which is the kind of the engine's closing parenthesis.
// Takes bareQuery (bool) which is true when the query may follow the table with no AS.
//
// Returns int which indexes the query's first token, or -1 when the statement creates no
// table from a query.
func CreateTableQueryStart[K comparable](tokens []Token[K], word, open, closing K, bareQuery bool) int {
	table := createdTable(tokens, word, open)
	if table < 0 {
		return -1
	}
	depth := 0
	for index := table + 1; index < len(tokens); index++ {
		current := tokens[index]
		switch {
		case current.Kind == open:
			depth++
		case current.Kind == closing:
			depth--
		case depth > 0:
		case current.IsKeyword(word, "AS"):
			if index+1 < len(tokens) {
				return index + 1
			}
			return -1
		case bareQuery && (current.IsKeyword(word, "SELECT") || current.IsKeyword(word, "WITH")):
			return index
		}
	}
	return -1
}

// createdTable finds the TABLE keyword of a CREATE statement, before any parenthesis.
//
// Takes tokens ([]Token[K]) which are the statement's tokens.
// Takes word (K) which is the kind of the engine's word tokens.
// Takes open (K) which is the kind of the engine's opening parenthesis.
//
// Returns int which indexes TABLE, or -1 when the statement does not open with CREATE or
// creates something else.
func createdTable[K comparable](tokens []Token[K], word, open K) int {
	if len(tokens) == 0 || !tokens[0].IsKeyword(word, "CREATE") {
		return -1
	}
	for index, current := range tokens {
		if current.Kind == open {
			return -1
		}
		if current.IsKeyword(word, "TABLE") {
			return index
		}
	}
	return -1
}
