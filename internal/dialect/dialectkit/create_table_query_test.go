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

package dialectkit_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

const (
	wordToken tokenKind = iota
	openToken
	closeToken
)

type tokenKind int

func words(text ...string) []dialectkit.Token[tokenKind] {
	tokens := make([]dialectkit.Token[tokenKind], 0, len(text))
	for _, value := range text {
		kind := wordToken
		switch value {
		case "(":
			kind = openToken
		case ")":
			kind = closeToken
		}
		tokens = append(tokens, dialectkit.Token[tokenKind]{Kind: kind, Value: value})
	}
	return tokens
}

func TestCreateTableQueryStartFindsTheQuery(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		tokens    []dialectkit.Token[tokenKind]
		bareQuery bool
		want      int
	}{
		{name: "after AS", tokens: words("CREATE", "TABLE", "t", "AS", "SELECT", "1"), want: 4},
		{name: "after a column list", tokens: words("CREATE", "TABLE", "t", "(", "a", "AS", "b", ")", "AS", "SELECT", "1"), want: 9},
		{name: "a temporary table", tokens: words("CREATE", "TEMP", "TABLE", "t", "AS", "(", "SELECT", "1", ")"), want: 5},
		{name: "no query", tokens: words("CREATE", "TABLE", "t", "(", "a", "INT", ")")},
		{name: "a view", tokens: words("CREATE", "VIEW", "v", "AS", "SELECT", "1")},
		{name: "AS at the end", tokens: words("CREATE", "TABLE", "t", "AS")},
		{name: "a bare query", tokens: words("CREATE", "TABLE", "t", "(", "a", "INT", ")", "SELECT", "1"), bareQuery: true, want: 7},
		{name: "a bare query where AS is needed", tokens: words("CREATE", "TABLE", "t", "SELECT", "1")},
		{name: "a parenthesis before TABLE", tokens: words("CREATE", "(", "TABLE", "t", "AS", "SELECT", "1")},
		{name: "a word before CREATE", tokens: words("garbage", "CREATE", "TABLE", "t", "AS", "SELECT", "1")},
		{name: "a parenthesis before CREATE", tokens: words(")", "CREATE", "TABLE", "t", "AS", "SELECT", "1")},
		{name: "no tokens", tokens: words()},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			want := testCase.want
			if want == 0 {
				want = -1
			}
			assert.Equal(t, want, dialectkit.CreateTableQueryStart(testCase.tokens, wordToken, openToken, closeToken, testCase.bareQuery))
		})
	}
}

func TestDiscardForgetsTheRecordedClauses(t *testing.T) {
	t.Parallel()

	recorder := dialectkit.NewSpanRecorder(0)
	recorder.RecordProjectionItems([]ast.ItemSpan{{}})
	recorder.Discard()

	assert.Empty(t, recorder.Finish(&ast.RawQueryAnalysis{}).ProjectionItems)
}

func TestDiscardOnANilRecorderDoesNothing(t *testing.T) {
	t.Parallel()

	var recorder *dialectkit.SpanRecorder
	assert.NotPanics(t, recorder.Discard)
}
