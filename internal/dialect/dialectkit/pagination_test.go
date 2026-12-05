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
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLiteralPaginationRequiresACompleteCount(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		clause string
		count  *uint64
	}{
		{"LIMIT 0", new(uint64(0))}, {"LIMIT 12 OFFSET 3", new(uint64(12))},
		{"OFFSET 2 ROWS FETCH FIRST ROW ONLY", new(uint64(1))}, {"LIMIT 10 PERCENT", nil},
		{"FETCH FIRST 3 ROWS WITH TIES", nil}, {"LIMIT 2 BY id", nil}, {"OFFSET 3 ROWS", nil}, {"LIMIT 2 + 3", nil},
		{"LIMIT 18446744073709551616", nil}, {"LIMIT -1", nil},
	} {
		t.Run(tc.clause, func(t *testing.T) {
			words := strings.Fields(tc.clause)
			tokens := make([]Token[string], 0, len(words))
			for _, s := range words {
				kind := "word"
				if _, err := strconv.Atoi(s); err == nil || s == "18446744073709551616" {
					kind = "number"
				}
				tokens = append(tokens, Token[string]{Kind: kind, Value: s})
			}
			require.Equal(t, tc.count, ReadPagination(tokens, "word", "number", ",", func(t Token[string]) bool { return t.Kind == "param" }).LiteralLimit)
		})
	}
}
