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
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Budget names an operation the harness bounds by a deadline.
type Budget string

const (
	// BudgetStatement bounds one statement of a fuzz input or an audit.
	BudgetStatement Budget = "statement"

	// BudgetInput bounds one database fuzz input.
	BudgetInput Budget = "input"

	// BudgetModes bounds one input run through every query mode.
	BudgetModes Budget = "modes"

	// BudgetExecution bounds one migration workflow, schema history or lifecycle input.
	BudgetExecution Budget = "execution"

	// BudgetEncoding bounds one encoding input.
	BudgetEncoding Budget = "encoding"

	// BudgetNullSweep bounds one golden case of the null sweep.
	BudgetNullSweep Budget = "null-sweep"

	// BudgetInterruption bounds one interrupted migration check.
	BudgetInterruption Budget = "interruption"

	// BudgetKill bounds one killed migration check.
	BudgetKill Budget = "kill"

	// BudgetConcurrency bounds one concurrent migrators check.
	BudgetConcurrency Budget = "concurrency"

	// BudgetWorkflow bounds one native workflow.
	BudgetWorkflow Budget = "workflow"

	// BudgetCLICommand bounds one sgl command.
	BudgetCLICommand Budget = "cli-command"

	// BudgetCLIBuild bounds building the sgl binary.
	BudgetCLIBuild Budget = "cli-build"

	// BudgetMigration bounds the migration runs a test races, so a lock that blocks a runner
	// for good fails the test.
	BudgetMigration Budget = "migration"

	// BudgetCleanup bounds a test's clean-up, such as dropping its schema.
	BudgetCleanup Budget = "cleanup"
)

const (
	// watchdogFactor is how many budgets pass before a watchdog stops a worker whose
	// operation ignores cancellation.
	watchdogFactor = 2

	// budgetReportVariable names a directory where each test process writes how long each
	// budgeted operation took, to measure an engine's budgets.
	budgetReportVariable = "SGL_BUDGET_REPORT"

	// budgetReportPermissions limits a budget report to its owner.
	budgetReportPermissions = 0o600
)

// defaultBudgets holds every operation's deadline, which every engine meets unless its
// suite sets a measured one.
var defaultBudgets = map[Budget]time.Duration{
	BudgetStatement:    5 * time.Second,
	BudgetInput:        20 * time.Second,
	BudgetModes:        80 * time.Second,
	BudgetExecution:    40 * time.Second,
	BudgetEncoding:     time.Minute,
	BudgetNullSweep:    30 * time.Second,
	BudgetInterruption: time.Minute,
	BudgetKill:         2 * time.Minute,
	BudgetConcurrency:  2 * time.Minute,
	BudgetWorkflow:     2 * time.Minute,
	BudgetCLICommand:   time.Minute,
	BudgetCLIBuild:     10 * time.Minute,
	BudgetMigration:    time.Minute,
	BudgetCleanup:      30 * time.Second,
}

// budgets holds the suite's deadlines. SetBudgets changes it before the tests run, so the
// tests read it without locking.
var budgets = maps.Clone(defaultBudgets)

// budgetUses records how long each operation took, when budgetReportVariable is set.
var budgetUses = &budgetRecord{uses: map[Budget]*budgetUse{}, directory: os.Getenv(budgetReportVariable), mutex: sync.Mutex{}}

// budgetRecord collects how long budgeted operations took.
type budgetRecord struct {
	// uses maps each operation to its record.
	uses map[Budget]*budgetUse

	// directory is where the report goes, or empty to record nothing.
	directory string

	// mutex guards uses.
	mutex sync.Mutex
}

// budgetUse is how long one operation took over a run.
type budgetUse struct {
	// total is the sum of every run's duration.
	total time.Duration

	// longest is the longest run.
	longest time.Duration

	// count is the number of runs.
	count int
}

// SetBudgets replaces the deadlines of the operations a suite's engine needs more time
// for, as measured on that engine. Call it from TestMain before Main.
//
// Takes measured (map[Budget]time.Duration) which maps each operation to its deadline.
//
// Panics when it names an operation the harness does not bound, or a deadline below the
// default, which would make a hang on that engine look like a failure elsewhere.
func SetBudgets(measured map[Budget]time.Duration) {
	for operation, deadline := range measured {
		base, known := defaultBudgets[operation]
		if !known || deadline < base {
			panic(fmt.Sprintf("budget %q of %v: unknown or below the default %v", operation, deadline, base))
		}
		budgets[operation] = deadline
	}
}

// Deadline returns the suite's deadline for an operation.
//
// Takes operation (Budget) which names the operation.
//
// Returns time.Duration which is the deadline.
func Deadline(operation Budget) time.Duration {
	return budgets[operation]
}

// watchdog returns when a watchdog stops a worker whose operation ignores cancellation.
//
// Takes operation (Budget) which names the operation.
//
// Returns time.Duration which is watchdogFactor of its deadlines.
func watchdog(operation Budget) time.Duration {
	return watchdogFactor * Deadline(operation)
}

// withBudget bounds an operation by the suite's deadline for it, ending the context with
// cause once that passes. Releasing the context records how long the operation took when
// a budget report was asked for.
//
// Takes operation (Budget) which names the operation.
// Takes cause (error) which the context ends with.
//
// Returns context.Context which bounds the operation.
// Returns context.CancelFunc which releases it.
func withBudget(parent context.Context, operation Budget, cause error) (context.Context, context.CancelFunc) {
	return withScaledBudget(parent, operation, 1, 1, cause)
}

// withScaledBudget bounds an operation whose work grows with a count, such as the modes
// an input runs through, by its deadline scaled from the count the deadline was measured
// for.
//
// Takes operation (Budget) which names the operation.
// Takes count (int) which is how many units the run does.
// Takes measured (int) which is how many units the deadline was measured with.
// Takes cause (error) which the context ends with.
//
// Returns context.Context which bounds the operation.
// Returns context.CancelFunc which releases it.
func withScaledBudget(parent context.Context, operation Budget, count, measured int, cause error) (context.Context, context.CancelFunc) {
	deadline := Deadline(operation) * time.Duration(max(count, measured)) / time.Duration(max(measured, 1))
	ctx, cancel := context.WithTimeoutCause(parent, deadline, cause)
	if budgetUses.directory == "" {
		return ctx, cancel
	}
	started := time.Now()
	var once sync.Once
	return ctx, func() {
		once.Do(func() { budgetUses.add(operation, time.Since(started)) })
		cancel()
	}
}

// add records one run of an operation.
//
// Takes operation (Budget) which names the operation.
// Takes took (time.Duration) which is how long it took.
//
// Safe for concurrent use with other record operations.
func (record *budgetRecord) add(operation Budget, took time.Duration) {
	record.mutex.Lock()
	defer record.mutex.Unlock()
	use := record.uses[operation]
	if use == nil {
		use = &budgetUse{total: 0, longest: 0, count: 0}
		record.uses[operation] = use
	}
	use.count++
	use.total += took
	use.longest = max(use.longest, took)
}

// write writes the record, one operation per line, to a file of the report directory
// named after the test binary and the process.
//
// Returns error when the file cannot be written.
//
// Safe for concurrent use because it holds the record lock while writing the report.
func (record *budgetRecord) write() error {
	if record.directory == "" {
		return nil
	}
	record.mutex.Lock()
	defer record.mutex.Unlock()
	var report strings.Builder
	for _, operation := range slices.SortedFunc(maps.Keys(record.uses), func(left, right Budget) int { return cmp.Compare(left, right) }) {
		use := record.uses[operation]
		fmt.Fprintf(&report, "%s\t%v\t%d\t%v\t%v\n", operation, Deadline(operation), use.count,
			(use.total / time.Duration(use.count)).Round(time.Millisecond), use.longest.Round(time.Millisecond))
	}
	name := fmt.Sprintf("%s-%d.tsv", filepath.Base(os.Args[0]), os.Getpid())
	return os.WriteFile(filepath.Join(record.directory, name), []byte(report.String()), budgetReportPermissions)
}
