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

package source

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/nullcheck"
)

func requireDocumentNullReadsAsPointer[T any](t *testing.T, source any) {
	t.Helper()
	nullcheck.RequireReadsLikeAPointer[T](t, func(target reflect.Value) error {
		read, err := sglReadClickHouseDocuments(target, source)
		require.True(t, read, "the source is a document")
		return err
	})
}

func TestReadClickHouseDocumentsReadsANullValueAsItReadsAPointer(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		read func(t *testing.T)
	}{
		{name: "a struct", read: func(t *testing.T) { requireDocumentNullReadsAsPointer[documentFields](t, document()) }},
		{name: "a string keeps the document's text", read: func(t *testing.T) { requireDocumentNullReadsAsPointer[string](t, document()) }},
		{name: "bytes keep the document's text", read: func(t *testing.T) { requireDocumentNullReadsAsPointer[[]byte](t, document()) }},
		{name: "json.RawMessage", read: func(t *testing.T) { requireDocumentNullReadsAsPointer[json.RawMessage](t, document()) }},
		{name: "a map", read: func(t *testing.T) { requireDocumentNullReadsAsPointer[map[string]any](t, document()) }},
		{name: "the generated JSON type", read: func(t *testing.T) { requireDocumentNullReadsAsPointer[sglClickHouseJSON](t, document()) }},
		{name: "an empty interface", read: func(t *testing.T) { requireDocumentNullReadsAsPointer[any](t, document()) }},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			testCase.read(t)
		})
	}
}
