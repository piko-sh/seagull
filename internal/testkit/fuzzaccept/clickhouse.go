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
	"seagull.sh/seagull/internal/testkit/engineprofile"
)

// ValuesInsert is an INSERT whose rows follow VALUES, split where a ClickHouse server's
// SQL parser stops and its row format reader starts.
type ValuesInsert struct {
	// Head is the statement up to and including VALUES or FORMAT Values.
	Head string

	// Target names the target table.
	Target string

	// Rows is the text after the head, which the row format reader reads.
	Rows string

	// Columns lists the column list's names, or is nil without a list.
	Columns []string
}

// SplitValuesInsert splits an INSERT whose source is VALUES or FORMAT Values.
//
// Takes statement (string) which is the statement.
//
// Returns ValuesInsert which holds the parts.
// Returns bool which is false for any other statement.
func SplitValuesInsert(statement string) (ValuesInsert, bool) {
	tokens := tokenise(statement)
	parts, found := findInsert(tokens)
	if !found || parts.source >= len(tokens) {
		return ValuesInsert{}, false
	}
	rows := parts.source + 1
	switch {
	case tokens[parts.source].is("VALUES"):
	case tokens[parts.source].is("FORMAT") && rows < len(tokens) && tokens[rows].is("Values"):
		rows++
	default:
		return ValuesInsert{}, false
	}
	return ValuesInsert{
		Head: render(engineprofile.ClickHouse, tokens[:rows]), Target: parts.target,
		Rows: render(engineprofile.ClickHouse, tokens[rows:]), Columns: parts.columns,
	}, true
}

// CreateQuery finds the query a CREATE TABLE or CREATE VIEW statement is made from.
//
// Takes statement (string) which is the statement.
//
// Returns string which is the query after the first AS outside parentheses.
// Returns bool which is false for another statement or one without such a query.
func CreateQuery(statement string) (string, bool) {
	tokens := tokenise(statement)
	if len(tokens) == 0 || !tokens[0].is("CREATE") {
		return "", false
	}
	index := topLevelIndex(tokens, 1, func(token) bool { return false }, func(index int) bool {
		return tokens[index].is("AS") && startsQuery(tokens, index+1)
	})
	if index >= len(tokens) {
		return "", false
	}
	return render(engineprofile.ClickHouse, tokens[index+1:]), true
}
