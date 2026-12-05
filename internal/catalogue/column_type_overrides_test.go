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

package catalogue

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/scaling"
)

func overrideCatalogue() *sqlmodel.Catalogue {
	return &sqlmodel.Catalogue{
		DefaultSchema: "public",
		SearchPath:    []string{"public"},
		Identifiers:   sqlmodel.IdentifierCase{Unquoted: sqlmodel.IdentifierFoldingLower, Insensitive: false},
		Schemas: map[string]*sqlmodel.Schema{
			"public": {Tables: map[string]*sqlmodel.Table{
				"users": {Name: "users", Columns: []sqlmodel.Column{{Name: "id"}, {Name: "settings"}}},
			}},
			"audit": {Tables: map[string]*sqlmodel.Table{
				"users": {Name: "users", Columns: []sqlmodel.Column{{Name: "id"}, {Name: "settings"}}},
			}},
			"empty": nil,
		},
	}
}

func TestParseColumnReference(t *testing.T) {
	t.Parallel()

	reference, err := ParseColumnReference("users.settings")
	require.NoError(t, err)
	assert.Equal(t, ColumnReference{Table: "users", Column: "settings"}, reference)

	reference, err = ParseColumnReference("audit.users.settings")
	require.NoError(t, err)
	assert.Equal(t, ColumnReference{Schema: "audit", Table: "users", Column: "settings"}, reference)

	for _, bad := range []string{"", "users", "a.b.c.d", ".settings", "users."} {
		_, err = ParseColumnReference(bad)
		require.ErrorIs(t, err, fault.ErrInvalidConfig, bad)
	}
}

func TestApplyColumnTypeOverrides(t *testing.T) {
	t.Parallel()

	catalogue := overrideCatalogue()
	directive := &sqlmodel.TypeDeclaration{Text: "example.com/directive.Kept"}
	catalogue.Schemas["public"].Tables["users"].Columns[0].Declaration = directive

	diagnostics := ApplyColumnTypeOverrides(catalogue, []sqlmodel.ColumnOverride{

		{Column: "AUDIT.Users.Settings", Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/audit.Settings"}},
		{Column: "public.users.id", Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/ignored.Ignored"}},
		{Column: "users.setings", Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/missing.Missing"}},
		{Column: "nowhere.users.settings", Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/missing.Missing"}},
		{Column: "malformed", Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/missing.Missing"}},
	})

	audit := catalogue.Schemas["audit"].Tables["users"].Columns[1]
	require.NotNil(t, audit.Declaration)
	assert.Equal(t, sqlmodel.TypeDeclaration{Text: "example.com/audit.Settings"}, *audit.Declaration)
	assert.Nil(t, catalogue.Schemas["public"].Tables["users"].Columns[1].Declaration)
	assert.Same(t, directive, catalogue.Schemas["public"].Tables["users"].Columns[0].Declaration)

	require.Len(t, diagnostics, 3)
	for _, diagnostic := range diagnostics {
		assert.Equal(t, diag.CodeUnknownOverrideMigrationColumn, diagnostic.Code)
		assert.Equal(t, diag.SeverityError, diagnostic.Severity)
	}
	assert.Equal(t, "users.settings", diagnostics[0].Suggestion)
	assert.Empty(t, ApplyColumnTypeOverrides(nil, nil))
	assert.Len(t, ApplyColumnTypeOverrides(nil, []sqlmodel.ColumnOverride{{Column: "users.id", Declaration: &sqlmodel.TypeDeclaration{Text: "X"}}}), 1)
}

func TestApplyColumnTypeOverridesFollowsTheSearchPath(t *testing.T) {
	t.Parallel()

	catalogue := overrideCatalogue()
	diagnostics := ApplyColumnTypeOverrides(catalogue, []sqlmodel.ColumnOverride{
		{Column: "users.settings", Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/public.Settings"}},
	})

	require.Empty(t, diagnostics)
	require.NotNil(t, catalogue.Schemas["public"].Tables["users"].Columns[1].Declaration)
	assert.Nil(t, catalogue.Schemas["audit"].Tables["users"].Columns[1].Declaration,
		"an unqualified override names the table the search path finds, not the first schema by name")
}

func TestAColumnTypeOverrideReachesThePartitionsOfItsTable(t *testing.T) {
	t.Parallel()

	catalogue, diagnostics := replayPostgresMigrations(t, partitionedMeasurements+`
CREATE TABLE measurements_2027 PARTITION OF measurements FOR VALUES FROM ('2027-01-01') TO ('2028-01-01')
	PARTITION BY RANGE (id);
CREATE TABLE measurements_2027_low PARTITION OF measurements_2027 FOR VALUES FROM (0) TO (100);
CREATE TABLE unrelated (reading numeric);
`)
	require.Empty(t, diagnostics)

	overrideDiagnostics := ApplyColumnTypeOverrides(catalogue, []sqlmodel.ColumnOverride{
		{Column: "measurements.reading", Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/readings.Reading"}},
	})

	require.Empty(t, overrideDiagnostics)
	want := sqlmodel.TypeDeclaration{Text: "example.com/readings.Reading"}
	for _, name := range []string{"measurements", "measurements_2026", "measurements_2027", "measurements_2027_low"} {
		column := catalogue.FindColumn("", name, "reading")
		require.NotNil(t, column.Declaration, name)
		require.Equal(t, want, *column.Declaration, name)
	}
	require.Nil(t, catalogue.FindColumn("", "unrelated", "reading").Declaration)
}

func TestAColumnTypeOverrideEndsOnPartitionsThatNameEachOther(t *testing.T) {
	t.Parallel()

	partitioned := func(name, parent string) *sqlmodel.Table {
		return &sqlmodel.Table{Name: name, Schema: "public", Columns: []sqlmodel.Column{{Name: "reading"}},
			PartitionOf: &sqlmodel.TableName{Schema: "public", Name: parent}}
	}
	testCases := []struct {
		name   string
		tables []*sqlmodel.Table
		want   []string
	}{
		{name: "a table partitioning itself", tables: []*sqlmodel.Table{partitioned("loop", "loop")}, want: []string{"loop"}},
		{
			name:   "two tables partitioning each other",
			tables: []*sqlmodel.Table{partitioned("loop", "other"), partitioned("other", "loop")},
			want:   []string{"loop", "other"},
		},
		{
			name: "a diamond of partitions",
			tables: []*sqlmodel.Table{
				{Name: "loop", Schema: "public", Columns: []sqlmodel.Column{{Name: "reading"}}},
				partitioned("left", "loop"), partitioned("right", "loop"), partitioned("bottom", "left"),
			},
			want: []string{"bottom", "left", "loop", "right"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			tables := make(map[string]*sqlmodel.Table, len(testCase.tables))
			for _, table := range testCase.tables {
				tables[table.Name] = table
			}
			catalogue := &sqlmodel.Catalogue{
				DefaultSchema: "public",
				SearchPath:    []string{"public"},
				Identifiers:   sqlmodel.IdentifierCase{Unquoted: sqlmodel.IdentifierFoldingLower, Insensitive: false},
				Schemas:       map[string]*sqlmodel.Schema{"public": {Name: "public", Tables: tables}},
			}

			var diagnostics []diag.SourceError
			scaling.Within(t, 100*time.Millisecond, func(context.Context) {
				diagnostics = ApplyColumnTypeOverrides(catalogue, []sqlmodel.ColumnOverride{
					{Column: "loop.reading", Declaration: &sqlmodel.TypeDeclaration{Text: "example.com/readings.Reading"}},
				})
			})

			require.Empty(t, diagnostics)
			var overridden []string
			for name, table := range tables {
				if table.Columns[0].Declaration != nil {
					overridden = append(overridden, name)
				}
			}
			assert.ElementsMatch(t, testCase.want, overridden)
		})
	}
}
