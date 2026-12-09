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

package apitest

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func runForwardingCheck(t *testing.T, functions Forwarding) *recordingTB {
	t.Helper()

	recorder := &recordingTB{TB: t}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		checkForwarding(recorder, functions)
	}()
	<-finished
	return recorder
}

func double(value int) int { return value * 2 }

func triple(value int) int { return value * 3 }

func offset(value int) int { return value + 1 }

func name(value string) string { return value }

func failing(int) int { panic("failing") }

func makeCounter() func() int { return func() int { return 0 } }

func makeNothing() func() int { return nil }

func deadline(ctx context.Context) error { return ctx.Err() }

func joined(first error, rest ...error) error { return errors.Join(append([]error{first}, rest...)...) }

func TestCheckForwarding(t *testing.T) {
	testCases := []struct {
		functions Forwarding
		name      string
		failures  int
	}{
		{name: "matching functions", functions: Forwarding{"Double": {Facade: double, Model: double}}, failures: 0},
		{name: "a differing result", functions: Forwarding{"Offset": {Facade: offset, Model: triple}}, failures: 1},
		{name: "a differing signature", functions: Forwarding{"Name": {Facade: name, Model: double}}, failures: 1},
		{name: "a value that is no function", functions: Forwarding{"Value": {Facade: 1, Model: double}}, failures: 1},
		{name: "both panicking", functions: Forwarding{"Failing": {Facade: failing, Model: failing}}, failures: 0},
		{name: "one panicking", functions: Forwarding{"Failing": {Facade: failing, Model: double}}, failures: 1},
		{name: "function results both set", functions: Forwarding{"Counter": {Facade: makeCounter, Model: makeCounter}}, failures: 0},
		{name: "a function result set once", functions: Forwarding{"Counter": {Facade: makeCounter, Model: makeNothing}}, failures: 1},
		{name: "a context parameter", functions: Forwarding{"Deadline": {Facade: deadline, Model: deadline}}, failures: 0},
		{name: "a variadic parameter", functions: Forwarding{"Joined": {Facade: joined, Model: joined}}, failures: 0},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := runForwardingCheck(t, testCase.functions)

			assert.Len(t, recorder.failures, testCase.failures, "%v", recorder.failures)
		})
	}
}

func TestCheckForwardingPassesForMatchingFunctions(t *testing.T) {
	CheckForwarding(t, Forwarding{"Double": {Facade: double, Model: double}})
}
