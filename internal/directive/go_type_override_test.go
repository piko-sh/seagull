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

package directive

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQueryHeaderRetainsTheDeclaredTypeAndItsSource(t *testing.T) {
	t.Parallel()
	for _, spelling := range []string{"example.org/money.Amount", "bad type", ""} {
		t.Run(spelling, func(t *testing.T) {
			t.Parallel()
			line := `-- sgl.column(id, go_type: "` + spelling + `")`
			block, diagnostics := parseSQL(t, newTestParser(), "-- sgl.query(Get, one)\n"+line+"\nSELECT 1 AS id;")
			require.Empty(t, diagnostics)
			require.Len(t, block.TypeDeclarations, 1)
			declared := block.TypeDeclarations[0]
			require.Equal(t, "id", declared.Target)
			require.Equal(t, spelling, declared.Text)
			require.Equal(t, 2, declared.Span.Line)
			require.Equal(t, `"`+spelling+`"`, line[declared.Span.Column-1:declared.Span.EndColumn-1])
		})
	}
}
