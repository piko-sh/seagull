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

package sqlexec

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/migrate"
	"seagull.sh/seagull/internal/sqllex"
)

func TestSessionStatementsMarksForeignKeyPragmas(t *testing.T) {
	t.Parallel()

	statements := []string{
		"PRAGMA foreign_keys = OFF",
		"CREATE TABLE t (id INTEGER)",
		"pragma FOREIGN_KEYS = ON",
	}
	require.Equal(t, map[int]bool{0: true, 2: true}, SQLite().engine.sessionStatements(sqllex.TokeniseStatements(SQLite().engine.rules, statements)))
	require.Nil(t, Postgres().engine.sessionStatements(sqllex.TokeniseStatements(SQLite().engine.rules, statements)), "an engine without such settings marks none")
	require.Nil(t, SQLite().engine.sessionStatements(sqllex.TokeniseStatements(SQLite().engine.rules, []string{"SELECT 1"})))
}

func TestClassificationPreservesCustomSplitAndCallbackInputs(t *testing.T) {
	t.Parallel()
	spec := minimalSpec()
	spec.Split = func(string) ([]string, error) { return []string{" ", "  SELECT 1 ", " VACUUM "}, nil }
	spec.SessionSetting = &sessionSettings{Read: "READ", Restore: "RESTORE %s", Matches: func(tokens []sqllex.Token) bool {
		require.Equal(t, 0, tokens[0].Start)
		tokens[0].Raw = "changed by observer"
		return false
	}}
	spec.Rules.RequiresNoTransaction = func(tokens []sqllex.Token) bool { return tokens[0].IsWord("VACUUM") }
	engine, err := engineFromSpec(&spec)
	require.NoError(t, err)
	run, err := engine.newStatementRun(t.Context(), migrationOrigin(migrate.MigrationRecord{Version: 1}), []byte("one custom file"), time.Now())
	require.NoError(t, err)
	require.Equal(t, []string{"SELECT 1", "VACUUM"}, run.statements)
	choice, err := run.chooseTransaction(t.Context(), true)
	require.NoError(t, err)
	require.Equal(t, refusedInTransaction, choice)
}

func TestSettingsAroundTransaction(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		session map[int]bool
		name    string
		before  []int
		after   []int
		count   int
		refused bool
	}{
		{name: "no session statements", count: 2, session: nil},
		{name: "opening and closing statements", count: 5, session: map[int]bool{0: true, 1: true, 3: true, 4: true}, before: []int{0, 1}, after: []int{3, 4}},
		{name: "every statement", count: 2, session: map[int]bool{0: true, 1: true}, before: []int{0, 1}},
		{name: "a statement between others", count: 3, session: map[int]bool{1: true}, refused: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			run := statementRun{
				session:    testCase.session,
				origin:     migrationOrigin(migrate.MigrationRecord{Version: 7, Name: "rebuild"}),
				statements: make([]string, testCase.count),
				resume:     -1,
			}
			before, after, err := run.settingsAroundTransaction()
			if testCase.refused {
				require.ErrorIs(t, err, migrate.ErrSettingInsideTransaction)
				return
			}
			require.NoError(t, err)
			require.Equal(t, testCase.before, before)
			require.Equal(t, testCase.after, after)
		})
	}
}
