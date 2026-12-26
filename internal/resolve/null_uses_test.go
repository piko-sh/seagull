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

package resolve

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPermitsDecidesWhetherAComparedParameterMayBeNull(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		use      nullUse
		nullable bool
		cast     bool
		want     bool
	}{
		{name: "no expression reads it", use: 0, nullable: true, want: true},
		{name: "compared with a nullable column", use: nullPointless, nullable: true, want: false},
		{name: "compared and tested for NULL", use: nullPointless | nullMeaningful, nullable: true, want: true},
		{name: "tested for NULL only", use: nullMeaningful, nullable: false, want: false},
		{name: "matched with a nullable column", use: nullMatches, nullable: false, want: true},
		{name: "matched where the placeholder declares its type", use: nullMatches, nullable: false, cast: true, want: false},
		{name: "matched through a cast", use: nullMatchesCast, nullable: false, cast: true, want: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.want, testCase.use.permits(testCase.nullable, !testCase.cast))
		})
	}
}

func TestCombineNullUsesKeepsWhatEachSideKnows(t *testing.T) {
	t.Parallel()

	require.Nil(t, combineNullUses(nil, nil))
	require.Equal(t, map[int]nullUse{1: nullPointless}, combineNullUses(nil, map[int]nullUse{1: nullPointless}))
	require.Equal(t, map[int]nullUse{1: nullPointless | nullMeaningful, 2: nullMatches},
		combineNullUses(map[int]nullUse{1: nullPointless}, map[int]nullUse{1: nullMeaningful, 2: nullMatches}))
}
