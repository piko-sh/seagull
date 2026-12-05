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

package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetBudgetsRefusesAnUnknownOperationOrALoweredDeadline(t *testing.T) {
	testCases := []struct {
		measured map[Budget]time.Duration
		name     string
	}{
		{name: "unknown operation", measured: map[Budget]time.Duration{Budget("nap"): time.Hour}},
		{name: "below the default", measured: map[Budget]time.Duration{BudgetStatement: time.Second}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Panics(t, func() { SetBudgets(testCase.measured) })
			assert.Equal(t, defaultBudgets[BudgetStatement], Deadline(BudgetStatement))
		})
	}
}

func TestEveryBudgetHasADeadlineAndAWatchdogBeyondIt(t *testing.T) {
	for operation, deadline := range defaultBudgets {
		assert.Positive(t, deadline, "%s", operation)
		assert.Greater(t, watchdog(operation), Deadline(operation), "%s", operation)
	}
}

func TestABudgetReportRecordsHowLongEachOperationTook(t *testing.T) {
	directory := t.TempDir()
	previous := budgetUses
	budgetUses = &budgetRecord{uses: map[Budget]*budgetUse{}, directory: directory, mutex: sync.Mutex{}}
	t.Cleanup(func() { budgetUses = previous })

	for range 2 {
		ctx, cancel := withBudget(t.Context(), BudgetStatement, errors.New("late"))
		_, hasDeadline := ctx.Deadline()
		require.True(t, hasDeadline)
		cancel()
		cancel()
	}
	_, cancel := withBudget(context.Background(), BudgetCleanup, errors.New("late"))
	cancel()
	require.NoError(t, budgetUses.write())

	reports, err := filepath.Glob(filepath.Join(directory, "*.tsv"))
	require.NoError(t, err)
	require.Len(t, reports, 1)
	content, err := os.ReadFile(reports[0])
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	require.Len(t, lines, 2)
	assert.True(t, strings.HasPrefix(lines[0], "cleanup\t30s\t1\t"), lines[0])
	assert.True(t, strings.HasPrefix(lines[1], "statement\t5s\t2\t"), lines[1])
}
