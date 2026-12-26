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

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSignFollowsKeywordTellsAKeywordFromAColumn(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		text   string
		signed bool
	}{
		{text: "LIMIT + p", signed: true},
		{text: "WHERE - p", signed: true},
		{text: "ORDER BY - p", signed: true},
		{text: "FETCH FIRST + p", signed: true},
		{text: "n BETWEEN - p", signed: true},
		{text: "n NOT BETWEEN - p", signed: true},
		{text: "OFFSET + p", signed: true},
		{text: "WHERE next - p"},
		{text: "WHERE first + p"},
		{text: "WHERE between + p"},
		{text: "depth + p"},
		{text: "\"where\" - p"},
		{text: "+ p"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.text, func(t *testing.T) {
			t.Parallel()

			words := strings.Fields(testCase.text)
			tokens := make([]Token[string], len(words))
			for index, word := range words {
				tokens[index] = Token[string]{Kind: "word", Value: strings.Trim(word, `"`), Quoted: strings.HasPrefix(word, `"`)}
			}
			cursor := &Cursor[string]{Tokens: tokens}

			require.Equal(t, testCase.signed, SignFollowsKeyword(cursor, len(words)-2, "word", "OFFSET"))
		})
	}
}
