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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"seagull.sh/seagull/internal/dialect/dialectkit"
)

const (
	commaToken tokenKind = iota + 3
	numberToken
)

var operands = []tokenKind{numberToken}

func row(text string) []dialectkit.Token[tokenKind] {
	fields := strings.Fields(text)
	tokens := make([]dialectkit.Token[tokenKind], 0, len(fields))
	for _, value := range fields {
		kind := wordToken
		switch value {
		case "(":
			kind = openToken
		case ")":
			kind = closeToken
		case ",":
			kind = commaToken
		case "1", "2", "3":
			kind = numberToken
		}
		tokens = append(tokens, dialectkit.Token[tokenKind]{Kind: kind, Value: value, Raw: value})
	}
	return tokens
}

func TestValuesRowErrorChecksTheRowsShape(t *testing.T) {
	t.Parallel()

	kinds := dialectkit.ListTokens[tokenKind]{Comma: commaToken, Openers: []tokenKind{openToken}, Closers: []tokenKind{closeToken}}
	cases := []struct {
		name    string
		row     string
		message string
		shape   dialectkit.ValuesRowShape[tokenKind]
	}{
		{name: "two values", row: "( 1 , 2 )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: 2, EmptyRow: false, Operands: operands}},
		{name: "any width", row: "( 1 , f ( 2 , 3 ) )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: -1, EmptyRow: false, Operands: operands}},
		{name: "a doubled comma", row: "( 1 , , 2 )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: -1, EmptyRow: false, Operands: operands}, message: "expected a value before ,"},
		{name: "a leading comma", row: "( , 1 )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: -1, EmptyRow: false, Operands: operands}, message: "expected a value before ,"},
		{name: "a trailing comma", row: "( 1 , )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: -1, EmptyRow: false, Operands: operands}, message: "expected a value before )"},
		{name: "an empty row", row: "( )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: -1, EmptyRow: false, Operands: operands}, message: "expected a value in the VALUES row"},
		{name: "an empty row of defaults", row: "( )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: -1, EmptyRow: true, Operands: operands}},
		{name: "an empty row for named columns", row: "( )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: 2, EmptyRow: true, Operands: operands}, message: "expected a value in the VALUES row"},
		{name: "two operands side by side", row: "( 1 2 , 3 )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: -1, EmptyRow: false, Operands: operands}, message: "expected an operator or a comma before 2"},
		{name: "operands apart in parentheses", row: "( f ( 1 ) , 2 )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: 2, EmptyRow: false, Operands: operands}},
		{name: "too few values", row: "( 1 )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: 2, EmptyRow: false, Operands: operands}, message: "the VALUES row holds 1 values for 2 columns"},
		{name: "too many values", row: "( 1 , 2 , 3 )", shape: dialectkit.ValuesRowShape[tokenKind]{Width: 2, EmptyRow: false, Operands: operands}, message: "the VALUES row holds 3 values for 2 columns"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tokens := row(testCase.row)
			err := dialectkit.ValuesRowError(tokens, 0, len(tokens)-1, kinds, testCase.shape)
			if testCase.message == "" {
				assert.Nil(t, err)
				return
			}
			if assert.NotNil(t, err) {
				assert.Equal(t, testCase.message, err.Message)
			}
		})
	}
}
