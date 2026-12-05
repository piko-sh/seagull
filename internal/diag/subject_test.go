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

package diag_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
)

func TestASubjectEncodesItsKindByName(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		subject diag.Subject
		encoded string
	}{
		{name: "a column", subject: diag.About(diag.SubjectColumn, "nmae"), encoded: `{"Name":"nmae","Kind":"column"}`},
		{name: "a relation", subject: diag.About(diag.SubjectRelation, "users"), encoded: `{"Name":"users","Kind":"relation"}`},
		{name: "no subject", subject: diag.Subject{}, encoded: `{"Name":"","Kind":"none"}`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			encoded, err := json.Marshal(testCase.subject)
			require.NoError(t, err)
			require.JSONEq(t, testCase.encoded, string(encoded))

			var decoded diag.Subject
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			require.Equal(t, testCase.subject, decoded)
		})
	}
}

func TestASubjectKindRefusesWhatItCannotName(t *testing.T) {
	t.Parallel()

	var kind diag.SubjectKind
	require.Error(t, kind.UnmarshalText([]byte("table")))
	_, err := diag.SubjectKind(99).MarshalText()
	require.Error(t, err)
	require.Equal(t, "SubjectKind(99)", diag.SubjectKind(99).String())
}
