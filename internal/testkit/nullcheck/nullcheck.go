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

package nullcheck

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	helpers "seagull.sh/seagull/internal/gogen/helpers/source"
)

// Null is the generated Null type, as the shared helpers declare it.
type Null[T any] = helpers.Null[T]

// RequireReadsLikeAPointer checks that read fills a Null[T] exactly as it fills a *T. The
// two reads must both succeed or both fail, and after a successful read the Null[T] must
// hold the pointer's value and be valid exactly when the pointer is non-nil.
//
// Takes t (testing.TB) which reports a difference.
// Takes read (func(reflect.Value) error) which reads the same driver value into the
// addressable target it is given.
func RequireReadsLikeAPointer[T any](t testing.TB, read func(target reflect.Value) error) {
	t.Helper()
	var pointer *T
	pointerErr := read(reflect.ValueOf(&pointer).Elem())
	var held Null[T]
	nullErr := read(reflect.ValueOf(&held).Elem())
	require.Equal(t, pointerErr == nil, nullErr == nil, "a pointer reads with error %v, a Null with error %v", pointerErr, nullErr)
	if pointerErr != nil {
		return
	}
	want := Null[T]{}
	if pointer != nil {
		want = helpers.NullOf(*pointer)
	}
	require.Equal(t, want, held, "a Null reads differently from a pointer")
}
