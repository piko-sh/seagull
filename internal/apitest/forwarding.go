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
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

// contextType identifies parameters that receive a live context in forwarding checks.
var contextType = reflect.TypeFor[context.Context]()

// Forwarding pairs each function of a facade with the function it forwards to, keyed by
// the facade function's name.
type Forwarding map[string]Forward

// Forward pairs a facade function with its model function. Instantiate generic functions
// before pairing them.
type Forward struct {
	// Facade is the facade's function.
	Facade any

	// Model is the function it forwards to.
	Model any
}

// outcome records a function call's results or whether the call panicked.
type outcome struct {
	// results holds the values returned by the call.
	results []reflect.Value

	// panicked reports a call that panicked.
	panicked bool
}

// CheckForwarding checks that facade and model functions have matching signatures and
// behave alike on zero arguments.
//
// Both calls receive a live context for context parameters. The check compares whether
// calls panic and whether function results are nil. It compares other results by value.
//
// Takes t (*testing.T) which is the test that fails on a difference.
// Takes functions (Forwarding) which pairs each facade function with its model.
func CheckForwarding(t *testing.T, functions Forwarding) {
	t.Helper()
	checkForwarding(t, functions)
}

// checkForwarding checks facade functions against their model functions using a test or
// benchmark reporter.
//
// Takes t (testing.TB) which is the test that fails on a difference.
// Takes functions (Forwarding) which pairs each facade function with its model.
func checkForwarding(t testing.TB, functions Forwarding) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(functions)) {
		pair := functions[name]
		facade, model := reflect.ValueOf(pair.Facade), reflect.ValueOf(pair.Model)
		if facade.Kind() != reflect.Func || model.Kind() != reflect.Func {
			t.Errorf("%s: the facade and the model must both be functions, got %T and %T", name, pair.Facade, pair.Model)
			continue
		}
		if facade.Type() != model.Type() {
			t.Errorf("%s: the facade's signature %s differs from the model's %s", name, facade.Type(), model.Type())
			continue
		}
		arguments := zeroArguments(facade.Type())
		compareOutcomes(t, name, callCapturingPanic(facade, arguments), callCapturingPanic(model, arguments))
	}
}

// compareOutcomes fails the test when two calls ended differently.
//
// Takes t (testing.TB) which is the test that fails on a difference.
// Takes name (string) which names the function in a failure.
// Takes facade (outcome) which records the facade call.
// Takes model (outcome) which records the model call.
func compareOutcomes(t testing.TB, name string, facade, model outcome) {
	t.Helper()
	if facade.panicked != model.panicked {
		t.Errorf("%s: the facade panicked: %t, the model panicked: %t", name, facade.panicked, model.panicked)
		return
	}
	for index := range model.results {
		want, got := model.results[index], facade.results[index]
		if want.Kind() == reflect.Func {
			assert.Equal(t, want.IsNil(), got.IsNil(), "%s: result %d is nil for one call only", name, index)
			continue
		}
		assert.Equal(t, want.Interface(), got.Interface(), "%s: result %d differs", name, index)
	}
}

// zeroArguments builds arguments for a forwarding check and omits variadic arguments.
//
// Takes signature (reflect.Type) which is the function's type.
//
// Returns []reflect.Value which holds one argument per fixed parameter.
func zeroArguments(signature reflect.Type) []reflect.Value {
	count := signature.NumIn()
	if signature.IsVariadic() {
		count--
	}
	arguments := make([]reflect.Value, 0, count)
	for index := range count {
		parameter := signature.In(index)
		if parameter == contextType {
			arguments = append(arguments, reflect.ValueOf(context.Background()))
			continue
		}
		arguments = append(arguments, reflect.Zero(parameter))
	}
	return arguments
}

// callCapturingPanic calls a function and records whether the call panics.
//
// Takes function (reflect.Value) which is the function.
// Takes arguments ([]reflect.Value) which are its arguments.
//
// Returns outcome which holds the results, or records the panic.
func callCapturingPanic(function reflect.Value, arguments []reflect.Value) (called outcome) {
	defer func() {
		if recovered := recover(); recovered != nil {
			called = outcome{results: nil, panicked: true}
		}
	}()
	return outcome{results: function.Call(arguments), panicked: false}
}
