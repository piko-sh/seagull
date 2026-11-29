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

package gotypes

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/testkit/scaling"
)

func TestParseGoTypeOverrideAcceptsWhatTheGeneratorWrites(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		raw  string
		want gomodel.GoType
	}{
		{raw: "string", want: gomodel.GoType{Package: "", Name: "string"}},
		{raw: "any", want: gomodel.GoType{Package: "", Name: "any"}},
		{raw: "Status", want: gomodel.GoType{Package: "", Name: "Status"}},
		{raw: "[]byte", want: gomodel.GoType{Package: "", Name: "[]byte"}},
		{raw: "*string", want: gomodel.GoType{Package: "", Name: "*string"}},
		{raw: "[]*int64", want: gomodel.GoType{Package: "", Name: "[]*int64"}},
		{raw: " time.Time ", want: gomodel.GoType{Package: "time", Name: "Time"}},
		{raw: "encoding/json.RawMessage", want: gomodel.GoType{Package: "encoding/json", Name: "RawMessage"}},
		{raw: "github.com/google/uuid.UUID", want: gomodel.GoType{Package: "github.com/google/uuid", Name: "UUID"}},
		{raw: "github.com/cockroachdb/apd/v3.Decimal", want: gomodel.GoType{Package: "github.com/cockroachdb/apd/v3", Name: "Decimal"}},
		{raw: "example.com/menu_items.Status", want: gomodel.GoType{Package: "example.com/menu_items", Name: "Status"}},
		{raw: "*example.com/menu.Pence", want: gomodel.GoType{Package: "example.com/menu", Name: "*Pence"}},
		{raw: "[]example.com/menu.Pence", want: gomodel.GoType{Package: "example.com/menu", Name: "[]Pence"}},
		{raw: "example.com/my-menu.Status", want: gomodel.GoType{Package: "example.com/my-menu", Name: "Status"}},
		{raw: "gopkg.in/guregu/null.v4.String", want: gomodel.GoType{Package: "gopkg.in/guregu/null.v4", Name: "String"}},
		{raw: "github.com/twpayne/go-geom.Point", want: gomodel.GoType{Package: "github.com/twpayne/go-geom", Name: "Point"}},
		{raw: "k8s.io/api/core/v1.Pod", want: gomodel.GoType{Package: "k8s.io/api/core/v1", Name: "Pod"}},
		{raw: "uuid.UUID", want: gomodel.GoType{Package: "uuid", Name: "UUID"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.raw, func(t *testing.T) {
			t.Parallel()

			goType, problem := ParseGoTypeOverride(testCase.raw)
			require.Empty(t, problem)
			require.NotNil(t, goType)
			require.Equal(t, testCase.want, *goType)
		})
	}
}

func TestParseGoTypeOverrideRejectsWhatTheGeneratorCannotWrite(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		raw         string
		wantProblem string
	}{
		{raw: "", wantProblem: "names no type"},
		{raw: "   ", wantProblem: "names no type"},
		{raw: "*", wantProblem: "names no type"},
		{raw: "[]", wantProblem: "names no type"},
		{raw: "bad type", wantProblem: `"bad type" is not a Go type name`},
		{raw: "not a type", wantProblem: `"not a type" is not a Go type name`},
		{raw: "map[string]int", wantProblem: `"map[string]int" is not a Go type name`},
		{raw: "chan int", wantProblem: "is not a Go type name"},
		{raw: "func()", wantProblem: "is not a Go type name"},
		{raw: "interface{}", wantProblem: "is not a Go type name"},
		{raw: "[4]byte", wantProblem: "is not a Go type name"},
		{raw: "Box[int", wantProblem: "is not a Go type name"},
		{raw: "example.com/menu.Status[.Code]", wantProblem: "names no package"},
		{raw: "type", wantProblem: `"type" is not a Go type name`},
		{raw: "1abc", wantProblem: "is not a Go type name"},
		{raw: "example.com/menu.123", wantProblem: `"123" is not a Go type name`},
		{raw: "example.com/menu.Status[int]]", wantProblem: "is not a Go type name"},
		{raw: "example.com/menu.status", wantProblem: `"status" is not exported`},
		{raw: "example.com/menu", wantProblem: "is not a Go type name"},
		{raw: ".UUID", wantProblem: "names no package"},
		{raw: "uuid.", wantProblem: "names no type"},
		{raw: "example.com//menu.Status", wantProblem: `"example.com//menu" is not a valid import path`},
		{raw: "example.com/menu/.Status", wantProblem: "is not a valid import path"},
		{raw: "/menu.Status", wantProblem: "is not a valid import path"},
		{raw: "example.com/../menu.Status", wantProblem: "is not a valid import path"},
		{raw: "example com/menu.Status", wantProblem: "is not a valid import path"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.raw, func(t *testing.T) {
			t.Parallel()

			goType, problem := ParseGoTypeOverride(testCase.raw)
			require.Nil(t, goType)
			require.Contains(t, problem, testCase.wantProblem)
		})
	}
}

func TestParseGoTypeOverrideReadsAnInstanceOfAGenericType(t *testing.T) {
	t.Parallel()

	option := gomodel.GoType{Package: "github.com/x/opt", Name: "Option"}
	identifier := gomodel.GoType{Package: "uuid", Name: "UUID"}
	tests := []struct {
		raw  string
		want gomodel.GoType
	}{
		{raw: "github.com/x/opt.Option[uuid.UUID]", want: gomodel.NewGoInstance(option, identifier)},
		{raw: "github.com/x/opt.Option[github.com/x/opt.Option[int]]", want: gomodel.NewGoInstance(option, gomodel.NewGoInstance(option, gomodel.GoType{Name: "int"}))},
		{raw: "Box[int, string]", want: gomodel.NewGoInstance(gomodel.GoType{Name: "Box"}, gomodel.GoType{Name: "int"}, gomodel.GoType{Name: "string"})},
	}
	for _, testCase := range tests {
		t.Run(testCase.raw, func(t *testing.T) {
			t.Parallel()

			goType, problem := ParseGoTypeOverride(testCase.raw)
			require.Empty(t, problem)
			require.NotNil(t, goType)
			require.Equal(t, testCase.want, *goType)
		})
	}
}

func TestCheckGoTypeOverride(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		goType      gomodel.GoType
		wantProblem string
	}{
		{name: "built-in", goType: gomodel.GoType{Package: "", Name: "string"}},
		{name: "byte slice", goType: gomodel.GoType{Package: "", Name: "[]byte"}},
		{name: "qualified", goType: gomodel.GoType{Package: "example.com/app/text", Name: "Text"}},
		{name: "qualified pointer", goType: gomodel.GoType{Package: "example.com/app/text", Name: "*Text"}},
		{name: "no name", goType: gomodel.GoType{Package: "example.com/app/text", Name: ""}, wantProblem: "names no type"},
		{name: "spaced name", goType: gomodel.GoType{Package: "", Name: "bad type"}, wantProblem: "is not a Go type name"},
		{name: "map", goType: gomodel.GoType{Package: "", Name: "map[string]int"}, wantProblem: "is not a Go type name"},
		{name: "numeric name", goType: gomodel.GoType{Package: "example.com/menu", Name: "123"}, wantProblem: "is not a Go type name"},
		{name: "unexported", goType: gomodel.GoType{Package: "example.com/menu", Name: "status"}, wantProblem: "is not exported"},
		{name: "bad path", goType: gomodel.GoType{Package: "example.com/my menu", Name: "Status"}, wantProblem: "is not a valid import path"},
		{name: "the standard library's UUID", goType: gomodel.GoType{Package: "uuid", Name: "UUID"}},
		{name: "an instance", goType: gomodel.GoType{Package: "github.com/x/opt", Name: "Option[uuid.UUID]"}},
		{name: "an instance of an unexported argument", goType: gomodel.GoType{Package: "github.com/x/opt", Name: "Option[example.com/y.z]"}, wantProblem: `"z" is not exported`},
		{name: "an instance with an empty argument", goType: gomodel.GoType{Package: "github.com/x/opt", Name: "Option[]"}, wantProblem: "names no type"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			problem := CheckGoTypeOverride(testCase.goType)
			if testCase.wantProblem == "" {
				require.Empty(t, problem)
				return
			}
			require.Contains(t, problem, testCase.wantProblem)
		})
	}
}

func nestedOption(depth int) string {
	return strings.Repeat("example.com/o.Option[", depth) + "int" + strings.Repeat("]", depth)
}

func TestParseGoTypeOverrideBoundsTheLengthAndNestingOfAValue(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		raw         string
		wantProblem string
	}{
		{name: "type arguments nested to the limit", raw: strings.Repeat("Option[", maxGoTypeArgumentDepth) + "int" + strings.Repeat("]", maxGoTypeArgumentDepth)},
		{
			name:        "type arguments nested past the limit",
			raw:         strings.Repeat("Option[", maxGoTypeArgumentDepth+1) + "int" + strings.Repeat("]", maxGoTypeArgumentDepth+1),
			wantProblem: "its type arguments nest more than 16 levels deep",
		},
		{name: "a value as long as the limit", raw: strings.Repeat("A", maxGoTypeLength)},
		{name: "a value one character too long", raw: strings.Repeat("A", maxGoTypeLength+1), wantProblem: "it is longer than the 1024 characters a go_type may hold"},
		{name: "a value of multi-byte characters as long as the limit", raw: strings.Repeat("Ü", maxGoTypeLength)},
		{name: "a deeply nested value", raw: nestedOption(4_000), wantProblem: "it is longer than the 1024 characters a go_type may hold"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			goType, problem := ParseGoTypeOverride(testCase.raw)
			if testCase.wantProblem == "" {
				require.Empty(t, problem)
				require.NotNil(t, goType)
				return
			}
			require.Nil(t, goType)
			require.Equal(t, testCase.wantProblem, problem)
			require.Equal(t, testCase.wantProblem, CheckGoTypeOverride(gomodel.GoType{Package: "", Name: strings.TrimSpace(testCase.raw)}))
		})
	}
}

func TestParseGoTypeOverrideRefusesADeeplyNestedValueQuickly(t *testing.T) {
	t.Parallel()

	raw := nestedOption(4_000)
	scaling.Within(t, 50*time.Millisecond, func(context.Context) {
		value, problem := ParseGoTypeOverride(raw)
		require.Nil(t, value)
		require.Contains(t, problem, "longer than")
		require.Less(t, len(problem), maxGoTypeLength)
	})
}
