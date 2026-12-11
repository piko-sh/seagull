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

package postgres

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/ast"
)

func TestAConditionalOfOnlyUntypedBranchesIsRecorded(t *testing.T) {
	t.Parallel()

	type site struct {
		construct string
		text      string
		parameter int
		compared  bool
	}
	testCases := []struct {
		name  string
		sql   string
		sites []site
	}{
		{name: "an assigned COALESCE of two parameters", sql: "UPDATE users SET name = COALESCE($1, $2) WHERE id = 1",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: false}}},
		{name: "a compared COALESCE of two parameters", sql: "SELECT id FROM users WHERE name = COALESCE($1, $2)",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: true}}},
		{name: "a CASE whose results are a parameter and NULL", sql: "UPDATE users SET name = CASE WHEN id = 1 THEN $1 END WHERE id = 2",
			sites: []site{{construct: "CASE", text: "$1", parameter: 1, compared: false}}},
		{name: "a CASE whose results are a parameter and a quoted literal", sql: "UPDATE users SET name = CASE WHEN id = 1 THEN $1 ELSE 'x' END",
			sites: []site{{construct: "CASE", text: "$1", parameter: 1, compared: false}}},
		{name: "a COALESCE of a parameter and a quoted literal", sql: "UPDATE users SET name = COALESCE($1, 'epoch') WHERE id = 1",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: false}}},
		{name: "a GREATEST of two parameters", sql: "SELECT id FROM users WHERE id = GREATEST($1, $2)",
			sites: []site{{construct: "GREATEST", text: "$1", parameter: 1, compared: true}}},
		{name: "a pg_catalog LEAST of two parameters", sql: "SELECT id FROM users WHERE id = pg_catalog.least($1, $2)",
			sites: []site{{construct: "LEAST", text: "$1", parameter: 1, compared: true}}},
		{name: "a NULLIF of two named parameters", sql: "UPDATE users SET name = NULLIF(:name, :blank) WHERE id = 1",
			sites: []site{{construct: "NULLIF", text: ":name", parameter: 1, compared: false}}},
		{name: "nested conditionals record their first parameter once", sql: "UPDATE users SET name = COALESCE($1, COALESCE($2, $3)) WHERE id = 1",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: false}}},
		{name: "values an INSERT reads from a query", sql: "INSERT INTO users (id, name) SELECT 1, COALESCE($1, $2)",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: false}}},
		{name: "parameters typed by a join condition", sql: "SELECT COALESCE($1, $2) AS picked FROM users u JOIN posts p ON p.title = $1 AND p.title = $2"},
		{name: "a select list typed before WHERE", sql: "SELECT COALESCE($1, $2) AS picked FROM users WHERE name = $1 AND name = $2",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: false}}},
		{name: "a parameter typed in a CTE", sql: "WITH old AS (SELECT id FROM users WHERE name = $1) UPDATE users SET name = COALESCE($1, $2) WHERE id IN (SELECT id FROM old)"},
		{name: "a parameter typed in a subquery", sql: "UPDATE users SET name = COALESCE($1, $2) WHERE id IN (SELECT user_id FROM posts WHERE title = $1)"},
		{name: "a typed branch", sql: "UPDATE users SET name = COALESCE($1, name) WHERE id = 1"},
		{name: "a cast branch", sql: "UPDATE users SET name = COALESCE($1::text, $2) WHERE id = 1"},
		{name: "a schema-qualified function of another schema", sql: "SELECT id FROM users WHERE id = other.greatest($1, $2)"},
		{name: "a parameter tested with IS NULL stays untyped", sql: "SELECT id FROM users WHERE $1 IS NULL AND name = COALESCE($1, $2)",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: true}}},
		{name: "a parameter tested with IS DISTINCT FROM NULL stays untyped", sql: "SELECT id FROM users WHERE $1 IS DISTINCT FROM NULL AND name = COALESCE($1, $2)",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: true}}},
		{name: "a conditional inside IS DISTINCT FROM NULL", sql: "SELECT id FROM users WHERE COALESCE($1, $2) IS DISTINCT FROM NULL",
			sites: []site{{construct: "COALESCE", text: "$1", parameter: 1, compared: false}}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			analysis := analyseQuery(t, newPostgresCatalogue(), testCase.sql)

			var got []site
			for _, recorded := range analysis.UntypedBranches {
				require.True(t, recorded.Span.Known(), "%+v", recorded)
				got = append(got, site{
					construct: recorded.Construct,
					text:      testCase.sql[recorded.Span.Start:recorded.Span.End],
					parameter: recorded.Parameter,
					compared:  recorded.Compared,
				})
			}
			assert.Equal(t, testCase.sites, got)
		})
	}
}

func TestCockroachDBRecordsNoUntypedBranches(t *testing.T) {
	t.Parallel()

	analysis := &ast.RawQueryAnalysis{ParameterReferences: []ast.RawParameterReference{{Number: 1}, {Number: 2}}}
	assert.Nil(t, untypedBranchSites(analysis, untypedPlaces{pagination: nil, onlyNullTests: true}, nil))
	assert.Nil(t, untypedBranchSites(nil, untypedPlaces{pagination: nil, onlyNullTests: false}, nil))
}

func TestADeepChainOfConditionalsIsWalkedWithinTheDepthLimit(t *testing.T) {
	t.Parallel()

	sql := "UPDATE users SET name = " + strings.Repeat("COALESCE($1, ", 60) + "$2" + strings.Repeat(")", 60) + " WHERE id = 1"
	analysis := analyseQuery(t, newPostgresCatalogue(), sql)
	require.Len(t, analysis.UntypedBranches, 1)
	assert.Equal(t, 1, analysis.UntypedBranches[0].Parameter)
}

func TestAWarningAboutAnIsNullOperandNamesItsParameter(t *testing.T) {
	t.Parallel()

	analysis := analyseQuery(t, newPostgresCatalogue(), "SELECT id FROM users WHERE (:name IS NULL OR name = :name)")
	require.Len(t, analysis.Warnings, 1)
	assert.Equal(t, 1, analysis.Warnings[0].NullTestParameter)

	analysis = analyseQuery(t, newPostgresCatalogue(), "SELECT -$1 AS negated")
	require.Len(t, analysis.Warnings, 1)
	assert.Zero(t, analysis.Warnings[0].NullTestParameter)
}
