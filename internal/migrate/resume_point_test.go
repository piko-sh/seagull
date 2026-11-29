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

package migrate

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/sqlfile"
)

func TestResumePointRefusesARollbackThatStoppedPartWay(t *testing.T) {
	t.Parallel()

	pending := []sqlfile.MigrationFile{{Version: 2, Name: "sails", Filename: "0002_sails.up.sql"}}
	tests := []struct {
		name        string
		rollingBack bool
		wantResume  bool
	}{
		{name: "an interrupted up resumes", rollingBack: false, wantResume: true},
		{name: "an interrupted rollback blocks the run", rollingBack: true, wantResume: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			applied := []AppliedMigration{{Version: 2, Name: "sails", Dirty: true, RollingBack: testCase.rollingBack, LastStatement: new(-1)}}

			resume, err := resumePoint(t.Context(), pending, applied)

			if testCase.wantResume {
				require.NoError(t, err)
				require.Equal(t, int64(2), resume.Version)
				return
			}
			var dirty *DirtyMigrationError
			require.ErrorAs(t, err, &dirty)
			require.Equal(t, int64(2), dirty.Version)
			require.Nil(t, resume)
		})
	}
}
