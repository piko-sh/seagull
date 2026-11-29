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

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/dialectkit"
)

func TestQualifiedNamePreservesTheWrittenIdentifierTokens(t *testing.T) {
	t.Parallel()
	const sql = `"A.x" . "s""n".items`
	schema := dialectkit.Token[testKind]{Kind: kindWord, Raw: `"s""n"`, Value: `s"n`, Start: 8, End: 14, Quoted: true}
	cursor := newTestCursor(quotedWord("A.x", 0), symbol(".", 6), schema, symbol(".", 14), word("items", 15))
	name, err := dialectkit.ReadQualifiedName(&cursor, kindSymbol, func() (string, error) {
		return cursor.Advance().Value, nil
	}, func(int) bool { return true })
	require.NoError(t, err)
	require.Equal(t, 3, name.Len())
	require.Equal(t, schema, name.Part(1))
	localSchema, localObject := name.LocalPair()
	require.Equal(t, schema.Value, localSchema)
	require.Equal(t, "items", localObject)
	require.Equal(t, schema, name.Parent().Part(1))
	issue := name.Unmodelled(sql)
	require.Equal(t, [3]string{`"A.x"`, schema.Raw, "items"}, issue.Parts)
	spelling, offset := issue.Location()
	require.Equal(t, sql, spelling)
	require.Zero(t, offset)
}
