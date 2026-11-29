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
	"runtime/debug"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExceedsBudgetComparesElapsedWithTheBudget(t *testing.T) {
	testCases := []struct {
		name    string
		elapsed time.Duration
		budget  time.Duration
		want    bool
	}{
		{name: "well inside the budget", elapsed: time.Millisecond, budget: time.Second, want: false},
		{name: "exactly at the budget", elapsed: time.Second, budget: time.Second, want: false},
		{name: "past the budget", elapsed: 2 * time.Second, budget: time.Second, want: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, exceedsBudget(testCase.elapsed, testCase.budget))
		})
	}
}

func TestFastestInterleavedComparesTheFastestRunOfEachWorkload(t *testing.T) {
	testCases := []struct {
		name        string
		smaller     []time.Duration
		larger      []time.Duration
		wantSmaller time.Duration
		wantLarger  time.Duration
		wantLinear  bool
	}{
		{
			name:        "a stall in some runs of linear work is ignored",
			smaller:     []time.Duration{10 * time.Millisecond, 90 * time.Millisecond, 11 * time.Millisecond, 10 * time.Millisecond, 12 * time.Millisecond},
			larger:      []time.Duration{400 * time.Millisecond, 40 * time.Millisecond, 41 * time.Millisecond, 300 * time.Millisecond, 42 * time.Millisecond},
			wantSmaller: 10 * time.Millisecond,
			wantLarger:  40 * time.Millisecond,
			wantLinear:  true,
		},
		{
			name:        "quadratic work fails even at its fastest",
			smaller:     []time.Duration{10 * time.Millisecond, 11 * time.Millisecond, 10 * time.Millisecond, 12 * time.Millisecond, 10 * time.Millisecond},
			larger:      []time.Duration{170 * time.Millisecond, 160 * time.Millisecond, 165 * time.Millisecond, 200 * time.Millisecond, 161 * time.Millisecond},
			wantSmaller: 10 * time.Millisecond,
			wantLarger:  160 * time.Millisecond,
			wantLinear:  false,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var order []string
			smallerRuns, largerRuns := 0, 0
			smaller := func() { order = append(order, "smaller") }
			larger := func() { order = append(order, "larger") }
			measure := func(workload func()) time.Duration {
				workload()
				if order[len(order)-1] == "smaller" {
					smallerRuns++
					return testCase.smaller[smallerRuns-1]
				}
				largerRuns++
				return testCase.larger[largerRuns-1]
			}

			smallerFastest, largerFastest := fastestInterleaved(smaller, larger, measure)

			assert.Equal(t, testCase.wantSmaller, smallerFastest)
			assert.Equal(t, testCase.wantLarger, largerFastest)
			assert.Equal(t, testCase.wantLinear, growth(smallerFastest, largerFastest) <= maximumGrowth)
			require.Len(t, order, 2*runsPerWorkload)
			for index := range order {
				want := "smaller"
				if index%2 == 1 {
					want = "larger"
				}
				assert.Equal(t, want, order[index], "the workloads take turns")
			}
		})
	}
}

var quadraticSink int

func TestLinearFailsWorkThatGrowsQuadratically(t *testing.T) {
	work := func(size int) func() {
		return func() {
			total := 0
			for outer := range size {
				for inner := range size {
					total += outer ^ inner
				}
			}
			quadraticSink = total
		}
	}
	recorder := &recordingTB{TB: t, failed: false}
	linear(recorder, work(2_000), work(8_000), true)
	assert.True(t, recorder.failed, "sixteen times the work fails at its fastest run")
}

func TestGrowthComparesMediansAboveTheTimingFloor(t *testing.T) {
	testCases := []struct {
		name    string
		smaller time.Duration
		larger  time.Duration
		want    float64
	}{
		{name: "linear work grows four times", smaller: 10 * time.Millisecond, larger: 40 * time.Millisecond, want: 4},
		{name: "quadratic work grows sixteen times", smaller: 10 * time.Millisecond, larger: 160 * time.Millisecond, want: 16},
		{name: "a smaller workload below the floor is timed at the floor", smaller: time.Microsecond, larger: 4 * time.Millisecond, want: 2},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.InDelta(t, testCase.want, growth(testCase.smaller, testCase.larger), 0.001)
		})
	}
}

func TestWithinRunsTheOperationWithACancellableContext(t *testing.T) {
	ran := false
	within(t, time.Second, func(ctx context.Context) {
		require.NoError(t, ctx.Err())
		_, hasDeadline := ctx.Deadline()
		require.True(t, hasDeadline)
		ran = true
	}, true)
	require.True(t, ran)
}

func TestLinearAcceptsWorkThatGrowsWithItsInput(t *testing.T) {
	work := func(size int) func() {
		return func() {
			total := 0
			for index := range size {
				total += index
			}
			_ = total
		}
	}
	linear(t, work(1_000), work(4_000), true)
}

func TestAnUntimedRunDoesEachWorkloadOnceAndChecksNoTime(t *testing.T) {
	operations, smaller, larger := 0, 0, 0
	within(t, time.Nanosecond, func(context.Context) { operations++ }, false)
	linear(t, func() { smaller++ }, func() { larger++ }, false)
	assert.Equal(t, 1, operations, "an untimed run does the operation once, past its budget or not")
	assert.Equal(t, 1, smaller)
	assert.Equal(t, 1, larger)
}

func TestTheExportedHelpersTimeTheWorkOnlyInTheTimingLane(t *testing.T) {
	testCases := []struct {
		name string
		lane string
		want func(ran int) bool
	}{
		{name: "in the timing lane", lane: "1", want: func(ran int) bool {
			return testing.CoverMode() != "" || ran >= 1+2*runsPerWorkload
		}},
		{name: "outside the timing lane", lane: "", want: func(ran int) bool { return ran == 3 }},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv(timingLaneVariable, testCase.lane)
			ran := 0
			Within(t, time.Second, func(context.Context) { ran++ })
			Linear(t, func() { ran++ }, func() { ran++ })
			assert.True(t, testCase.want(ran), "the workloads ran %d times", ran)
		})
	}
}

func TestATimedRunPausesTheCollectorAndRestoresIt(t *testing.T) {
	before := debug.SetGCPercent(100)
	defer debug.SetGCPercent(before)
	during := 0
	timeRun(func() {
		during = debug.SetGCPercent(-1)
		debug.SetGCPercent(during)
	})
	assert.Equal(t, -1, during, "the collector is paused while the workload runs")
	assert.Equal(t, 100, debug.SetGCPercent(100), "the collector's setting is restored afterwards")
}

func TestGrowsLinearlyAllowsSixTimesTheWorkAtFourTimesTheInput(t *testing.T) {
	testCases := []struct {
		name    string
		smaller int
		larger  int
		want    bool
	}{
		{name: "linear work grows four times", smaller: 1_000, larger: 4_000, want: true},
		{name: "n log n work grows a little more than four times", smaller: 10_000, larger: 48_000, want: true},
		{name: "work at the limit", smaller: 1_000, larger: 6_000, want: true},
		{name: "work just past the limit", smaller: 1_000, larger: 6_001, want: false},
		{name: "quadratic work grows sixteen times", smaller: 1_000 * 1_000, larger: 4_000 * 4_000, want: false},
		{name: "no work counted at the base size", smaller: 0, larger: 0, want: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, GrowsLinearly(testCase.smaller, testCase.larger))
		})
	}
}

type recordingTB struct {
	testing.TB
	failed bool
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Errorf(string, ...any) {
	r.failed = true
}

func (r *recordingTB) FailNow() {
	r.failed = true
}

func TestLinearCountFailsWorkThatGrowsQuadratically(t *testing.T) {
	quadratic := func(size int) int { return size * size }
	linearWork := func(size int) int { return 3*size + 1 }
	testCases := []struct {
		name       string
		count      func(size int) int
		wantFailed bool
	}{
		{name: "linear work passes", count: linearWork, wantFailed: false},
		{name: "quadratic work fails", count: quadratic, wantFailed: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &recordingTB{TB: t, failed: false}
			LinearCount(recorder, testCase.count(500), testCase.count(2_000))
			assert.Equal(t, testCase.wantFailed, recorder.failed)
		})
	}
}
