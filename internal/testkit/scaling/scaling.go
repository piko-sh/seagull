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

package scaling

import (
	"context"
	"errors"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	// runsPerWorkload is how many rounds each attempt runs, each round running the smaller
	// workload and then the larger, so both see the same spells of load.
	runsPerWorkload = 5

	// maximumGrowth is the largest ratio allowed between the larger workload, four times the
	// size of the smaller, and the smaller. Linear work grows about four times and quadratic
	// work about sixteen.
	maximumGrowth = 6

	// timingFloor is the shortest time the growth comparison trusts. A faster smaller
	// workload is compared as if it took this long, so timer noise cannot fail the test.
	timingFloor = 2 * time.Millisecond

	// attempts is how many times a timing is measured before the test fails. Work that grows
	// too fast misses on every attempt, but a busy machine rarely slows every one of them.
	attempts = 3

	// timingLaneVariable names the environment variable the serial timing lane sets. Times
	// are compared only there, where no other test runs beside the timed work.
	timingLaneVariable = "SEAGULL_TIMING_LANE"

	// cancellationSlack is how many budgets pass before the context Within hands the
	// operation is cancelled, so a run slowed by a busy machine is measured rather than
	// stopped part-way.
	cancellationSlack = 4
)

// errBudgetExceeded is the cause of the context Within hands an operation once its budget
// has elapsed.
var errBudgetExceeded = errors.New("the operation ran past its time budget")

// Within runs operation and fails the test when it takes longer than budget on every one
// of three attempts.
//
// After four times the budget, the operation's context is cancelled with
// errBudgetExceeded, allowing an operation that honours cancellation to stop. Outside the
// serial timing lane, and in coverage runs, the operation runs once and no time is
// checked, because other tests and instrumentation distort the timing.
//
// Takes t (testing.TB) which is the test.
// Takes budget (time.Duration) which is the longest the operation may take.
// Takes operation (func(ctx context.Context)) which is the work under test.
func Within(t testing.TB, budget time.Duration, operation func(ctx context.Context)) {
	t.Helper()

	within(t, budget, operation, timed())
}

// Linear fails the test when the larger workload, four times the size of the smaller,
// takes more than six times as long on every one of three attempts. Outside the serial
// timing lane, and in coverage runs, it runs each workload once and compares no times.
//
// Each attempt runs the two workloads in turn over several rounds and compares the
// fastest run of each. A busy machine only ever adds time to a run, so the fastest run is
// the closest measure of the work itself, and a pause in one run cannot make linear work
// look quadratic. Work that does grow quadratically is about sixteen times slower in its
// fastest run too, so it still fails.
//
// Takes t (testing.TB) which is the test.
// Takes smaller (func()) which runs the workload at its base size.
// Takes larger (func()) which runs the same workload at four times that size.
func Linear(t testing.TB, smaller, larger func()) {
	t.Helper()

	linear(t, smaller, larger, timed())
}

// LinearCount fails the test when the larger count of work, done on four times the input
// of the smaller, is more than six times the smaller.
//
// It holds counted work, such as comparisons, visits or tokens read, to the growth Linear
// holds time to. A count does not vary with the load on the machine, so it is checked on
// every run, coverage runs included.
//
// Takes t (testing.TB) which is the test.
// Takes smaller (int) which is the work counted at the base size, at least one.
// Takes larger (int) which is the work counted at four times that size.
func LinearCount(t testing.TB, smaller, larger int) {
	t.Helper()

	if GrowsLinearly(smaller, larger) {
		return
	}
	require.Failf(t, "the work grows faster than linearly",
		"four times the input counted %d units of work against %d", larger, smaller)
}

// GrowsLinearly reports whether the larger count of work, done on four times the input of
// the smaller, is at most six times the smaller. A test can use it to show that a naive
// algorithm would fail LinearCount.
//
// Takes smaller (int) which is the work counted at the base size.
// Takes larger (int) which is the work counted at four times that size.
//
// Returns bool which is false when the work grows too fast or the smaller count is not
// positive.
func GrowsLinearly(smaller, larger int) bool {
	if smaller < 1 {
		return false
	}
	return larger <= maximumGrowth*smaller
}

// timed reports whether times are compared, which happens in the serial timing lane (make
// test-timing), outside a coverage run.
//
// Returns bool which is true when the timing is checked.
func timed() bool {
	return testing.CoverMode() == "" && os.Getenv(timingLaneVariable) != ""
}

// within is Within, with the timing checked only when timed is set.
//
// Takes t (testing.TB) which is the test.
// Takes budget (time.Duration) which is the longest the operation may take.
// Takes operation (func(ctx context.Context)) which is the work under test.
// Takes timed (bool) which is false to run operation once and check no time.
func within(t testing.TB, budget time.Duration, operation func(ctx context.Context), timed bool) {
	t.Helper()

	if !timed {
		operation(t.Context())
		return
	}
	allowed := budget * raceSlowdown
	var elapsed time.Duration
	for range attempts {
		elapsed = timeOnce(t, allowed, operation)
		if !exceedsBudget(elapsed, allowed) {
			return
		}
	}
	require.Failf(t, "the operation ran past its budget",
		"the operation took %s on its last attempt, past its budget of %s", elapsed, allowed)
}

// linear is Linear, with the timing compared only when timed is set.
//
// Takes t (testing.TB) which is the test.
// Takes smaller (func()) which runs the workload at its base size.
// Takes larger (func()) which runs the same workload at four times that size.
// Takes timed (bool) which is false to run each workload once and compare no times.
func linear(t testing.TB, smaller, larger func(), timed bool) {
	t.Helper()

	if !timed {
		smaller()
		larger()
		return
	}

	var smallerFastest, largerFastest time.Duration
	for range attempts {
		smallerFastest, largerFastest = fastestInterleaved(smaller, larger, timeRun)
		if growth(smallerFastest, largerFastest) <= float64(maximumGrowth) {
			return
		}
	}
	require.Failf(t, "the work grows faster than linearly",
		"four times the input took %s against %s at its fastest on the last attempt", largerFastest, smallerFastest)
}

// timeOnce runs operation once under a context cancelled after cancellationSlack budgets
// and returns how long it took.
//
// Takes t (testing.TB) which is the test whose context the operation's derives from.
// Takes allowed (time.Duration) which is the budget.
// Takes operation (func(ctx context.Context)) which is the work under test.
//
// Returns time.Duration which is how long the operation took.
func timeOnce(t testing.TB, allowed time.Duration, operation func(ctx context.Context)) time.Duration {
	t.Helper()

	ctx, cancel := context.WithTimeoutCause(t.Context(), allowed*cancellationSlack, errBudgetExceeded)
	defer cancel()

	started := time.Now()
	operation(ctx)
	return time.Since(started)
}

// exceedsBudget reports whether an elapsed time is past a budget.
//
// Takes elapsed (time.Duration) which is how long the operation took.
// Takes budget (time.Duration) which is how long it was allowed.
//
// Returns bool which is true when the operation ran past its budget.
func exceedsBudget(elapsed, budget time.Duration) bool {
	return elapsed > budget
}

// fastestInterleaved runs the smaller and then the larger workload runsPerWorkload times
// and returns the fastest run of each.
//
// Takes smaller (func()) which runs the workload at its base size.
// Takes larger (func()) which runs it at four times that size.
// Takes measure (func(func()) time.Duration) which times one run.
//
// Returns smallerFastest (time.Duration) which is the smaller workload's fastest run.
// Returns largerFastest (time.Duration) which is the larger workload's fastest run.
func fastestInterleaved(smaller, larger func(), measure func(func()) time.Duration) (smallerFastest, largerFastest time.Duration) {
	smallerFastest, largerFastest = time.Duration(math.MaxInt64), time.Duration(math.MaxInt64)
	for range runsPerWorkload {
		smallerFastest = min(smallerFastest, measure(smaller))
		largerFastest = min(largerFastest, measure(larger))
	}
	return smallerFastest, largerFastest
}

// timeRun measures one workload with garbage collection paused.
//
// Collecting first keeps earlier allocations out of the measurement. Pausing collection
// keeps other tests' live heaps from affecting the measured scaling.
//
// Takes workload (func()) which is the work to time.
//
// Returns time.Duration which is how long it took.
func timeRun(workload func()) time.Duration {
	runtime.GC() //nolint:revive // isolates each timed run from the garbage of the one before
	previous := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(previous)
	started := time.Now()
	workload()
	return time.Since(started)
}

// growth returns how many times longer the larger workload took than the smaller, timing
// a smaller workload faster than timingFloor as if it had taken that long.
//
// Takes smaller (time.Duration) which is the smaller workload's fastest run.
// Takes larger (time.Duration) which is the larger workload's fastest run.
//
// Returns float64 which is the ratio of the two.
func growth(smaller, larger time.Duration) float64 {
	return float64(larger) / float64(max(smaller, timingFloor))
}
