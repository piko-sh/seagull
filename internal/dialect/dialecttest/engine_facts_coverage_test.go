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

package dialecttest

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
)

func infoFieldNames(infoType reflect.Type, prefix string) []string {
	var names []string
	for field := range infoType.Fields() {
		switch {
		case field.Anonymous && field.Type.Kind() == reflect.Struct:
			names = append(names, infoFieldNames(field.Type, prefix)...)
		case field.Type == reflect.TypeFor[dialect.DDLRules]():
			names = append(names, infoFieldNames(field.Type, prefix+field.Name+".")...)
		default:
			names = append(names, prefix+field.Name)
		}
	}
	return names
}

func TestEveryInfoFieldIsProbedLiveOrHasAReason(t *testing.T) {
	t.Parallel()

	probed := map[string][]string{}
	for _, probe := range engineFactProbes {
		for _, field := range probe.fields {
			probed[field] = append(probed[field], probe.name)
		}
	}
	fields := infoFieldNames(reflect.TypeFor[dialect.Info](), "")
	require.Contains(t, fields, "DDL.CreateTableIsAtomic", "the DDLRules block must be listed field by field")
	for _, field := range fields {
		_, isProbed := probed[field]
		reason, hasReason := engineFactsNotObservable[field]
		assert.True(t, isProbed || hasReason, "Info.%s is neither probed live in engineFactProbes nor listed in engineFactsNotObservable", field)
		assert.False(t, isProbed && hasReason, "Info.%s is probed by %v and also listed as not observable", field, probed[field])
		if hasReason {
			assert.NotEmpty(t, strings.TrimSpace(reason), "Info.%s needs a reason it is not observable", field)
		}
	}
	for field := range probed {
		assert.Contains(t, fields, field, "a probe names %s, which is no Info field", field)
	}
	for field := range engineFactsNotObservable {
		assert.Contains(t, fields, field, "engineFactsNotObservable names %s, which is no Info field", field)
	}
	t.Logf("%d Info fields: %d probed live, %d not observable", len(fields), len(probed), len(engineFactsNotObservable))
}

func TestEngineFactProbesHaveDistinctNamesAndEndWithTheTableChange(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, len(engineFactProbes))
	for _, probe := range engineFactProbes {
		require.NotNil(t, probe.run, probe.name)
		require.NotEmpty(t, probe.fields, probe.name)
		names = append(names, probe.name)
	}
	sorted := slices.Sorted(slices.Values(names))
	require.Len(t, slices.Compact(sorted), len(names), "probe names must be distinct")
	require.Equal(t, "ViewsFollowTheirTablesAsTheInfoSays", names[len(names)-1], "the probe that adds a column runs last")
}
