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
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/clickhouse"
	"seagull.sh/seagull/internal/dialect/cockroachdb"
	"seagull.sh/seagull/internal/dialect/duckdb"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestViewsReadingListsTheViewsInOrderAndForgetsDroppedOnes(t *testing.T) {
	t.Parallel()

	builder, _ := setupBuilderWithTable("items", sqlmodel.Column{Name: "id"})
	views := builder.catalogue.Schemas["public"].Views
	items := relationName{schema: "public", name: "items"}
	reads := func() map[relationName]struct{} { return map[relationName]struct{}{items: {}} }
	builder.viewReads = make(map[*sqlmodel.View]map[relationName]struct{})
	for _, name := range []string{"zebra", "apple", "mango"} {
		view := &sqlmodel.View{Name: name, Schema: "public"}
		views[name] = view
		builder.viewReads[view] = reads()
	}
	dropped := &sqlmodel.View{Name: "gone", Schema: "public"}
	builder.viewReads[dropped] = reads()

	reading := builder.viewsReading(items)

	names := make([]string, 0, len(reading))
	for _, view := range reading {
		names = append(names, view.Name)
	}
	require.Equal(t, []string{"apple", "mango", "zebra"}, names)
	require.NotContains(t, builder.viewReads, dropped)
}

func TestRestoreBrokenViewsMendsAViewOnceEveryRelationIsBack(t *testing.T) {
	t.Parallel()

	builder, _ := setupBuilderWithTable("items", sqlmodel.Column{Name: "id"})
	view := &sqlmodel.View{Name: "listing", Schema: "public"}
	builder.breakView(view, "broken")
	builder.catalogue.Schemas["public"].Views["listing"] = view
	builder.viewReads = map[*sqlmodel.View]map[relationName]struct{}{
		view: {{schema: "public", name: "items"}: {}, {schema: "public", name: "owners"}: {}},
	}

	builder.restoreBrokenViews()
	require.Equal(t, "broken", view.Broken, "owners is still missing")

	builder.catalogue.Schemas["public"].Tables["owners"] = &sqlmodel.Table{Name: "owners", Schema: "public"}
	builder.restoreBrokenViews()
	require.Empty(t, view.Broken)
}

func builderWithReadingViews(t *testing.T, rule dialect.ViewDependencyRule) *catalogueBuilder {
	t.Helper()

	builder, _ := setupBuilderWithTable("items", sqlmodel.Column{Name: "id"})
	builder.info.ViewsOnRename, builder.info.ViewsOnDrop = rule, rule
	views := builder.catalogue.Schemas["public"].Views
	builder.viewReads = make(map[*sqlmodel.View]map[relationName]struct{})
	for name, reads := range map[string]string{"second": "items", "first": "items", "nested": "first"} {
		view := &sqlmodel.View{Name: name, Schema: "public"}
		views[name] = view
		builder.viewReads[view] = map[relationName]struct{}{{schema: "public", name: reads}: {}}
	}
	return builder
}

func TestRenamingATableAViewReadsFollowsTheEngineRule(t *testing.T) {
	t.Parallel()

	t.Run("refuse names the first view", func(t *testing.T) {
		t.Parallel()

		builder := builderWithReadingViews(t, dialect.ViewsRefuse)

		err := builder.applyRenameToViews("public", "items", "goods")

		require.ErrorContains(t, err, "view first reads it")
	})
	t.Run("break marks every reading view", func(t *testing.T) {
		t.Parallel()

		builder := builderWithReadingViews(t, dialect.ViewsBreak)

		require.NoError(t, builder.applyRenameToViews("public", "items", "goods"))

		views := builder.catalogue.Schemas["public"].Views
		require.NotEmpty(t, views["first"].Broken)
		require.NotEmpty(t, views["second"].Broken)
		require.Empty(t, views["nested"].Broken)
	})
	t.Run("follow moves the reads to the new name", func(t *testing.T) {
		t.Parallel()

		builder := builderWithReadingViews(t, dialect.ViewsFollow)

		require.NoError(t, builder.applyRenameToViews("public", "items", "goods"))

		require.Empty(t, builder.viewsReading(relationName{schema: "public", name: "items"}))
		require.Len(t, builder.viewsReading(relationName{schema: "public", name: "goods"}), 2)
	})
}

func TestDroppingATableAViewReadsFollowsTheEngineRule(t *testing.T) {
	t.Parallel()

	drop := func(cascade bool) *ast.DroppedRelation {
		return &ast.DroppedRelation{Relation: sqlmodel.TableName{Schema: "public", Name: "items"}, Cascade: cascade}
	}

	t.Run("refuse without CASCADE", func(t *testing.T) {
		t.Parallel()

		builder := builderWithReadingViews(t, dialect.ViewsRefuse)

		require.ErrorContains(t, builder.applyDropToViews(drop(false), "public"), "view first reads it")
	})
	t.Run("CASCADE drops the reading views and the views reading them", func(t *testing.T) {
		t.Parallel()

		builder := builderWithReadingViews(t, dialect.ViewsRefuse)

		require.NoError(t, builder.applyDropToViews(drop(true), "public"))

		require.Empty(t, builder.catalogue.Schemas["public"].Views)
		require.Empty(t, builder.viewReads)
	})
	t.Run("break marks the reading views", func(t *testing.T) {
		t.Parallel()

		builder := builderWithReadingViews(t, dialect.ViewsBreak)

		require.NoError(t, builder.applyDropToViews(drop(false), "public"))

		require.NotEmpty(t, builder.catalogue.Schemas["public"].Views["first"].Broken)
	})
}

func TestARenameMoveOrDropReachesOnlyTheViewsThatReadTheTable(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine     dialect.DialectPort
		name       string
		migration  string
		wantErrors []string
		wantBroken bool
	}{
		{
			name:   "CockroachDB renames a table when the view reads a table of that name in another schema",
			engine: cockroachdb.New(),
			migration: "CREATE SCHEMA other;\nCREATE TABLE other.items (id INT);\nCREATE TABLE items (id INT);\n" +
				"CREATE VIEW v AS SELECT id FROM other.items;\nALTER TABLE items RENAME TO items2;",
		},
		{
			name:   "CockroachDB renames a table when the view reads a CTE of that name",
			engine: cockroachdb.New(),
			migration: "CREATE TABLE items (id INT);\nCREATE TABLE things (id INT);\n" +
				"CREATE VIEW v AS WITH items AS (SELECT id FROM things) SELECT id FROM items;\nALTER TABLE items RENAME TO items2;",
		},
		{
			name:   "CockroachDB still refuses to rename the table the view reads",
			engine: cockroachdb.New(),
			migration: "CREATE SCHEMA other;\nCREATE TABLE other.items (id INT);\nCREATE TABLE items (id INT);\n" +
				"CREATE VIEW v AS SELECT id FROM other.items;\nALTER TABLE other.items RENAME TO items2;",
			wantErrors: []string{"cannot rename table items because view v reads it"},
		},
		{
			name:       "CockroachDB refuses to move a table the view reads to another schema",
			engine:     cockroachdb.New(),
			migration:  "CREATE SCHEMA other;\nCREATE TABLE items (id INT);\nCREATE VIEW v AS SELECT id FROM items;\nALTER TABLE items SET SCHEMA other;",
			wantErrors: []string{"cannot move table items to schema other because view v reads it"},
		},
		{
			name:   "PostgreSQL drops a table when the view reads a table of that name in another schema",
			engine: postgres.New(),
			migration: "CREATE SCHEMA other;\nCREATE TABLE other.items (id INT);\nCREATE TABLE items (id INT);\n" +
				"CREATE VIEW v AS SELECT id FROM other.items;\nDROP TABLE items;",
		},
		{
			name:   "PostgreSQL drops a table when a subquery of the view reads a CTE of that name",
			engine: postgres.New(),
			migration: "CREATE TABLE items (id INT);\nCREATE TABLE things (id INT);\n" +
				"CREATE VIEW v AS WITH items AS (SELECT id FROM things) SELECT id FROM (SELECT id FROM items) s;\nDROP TABLE items;",
		},
		{
			name:   "PostgreSQL refuses to drop a table a CTE reads before a later CTE takes its name",
			engine: postgres.New(),
			migration: "CREATE TABLE items (id INT);\nCREATE TABLE things (id INT);\n" +
				"CREATE VIEW v AS WITH a AS (SELECT id FROM items), items AS (SELECT id FROM things) SELECT a.id FROM a, items;\n" +
				"DROP TABLE items;",
			wantErrors: []string{"cannot drop table items because view v reads it. Drop the view first or write CASCADE"},
		},
		{
			name:   "PostgreSQL keeps the view on a table moved to another schema",
			engine: postgres.New(),
			migration: "CREATE SCHEMA other;\nCREATE TABLE items (id INT);\nCREATE VIEW v AS SELECT id FROM items;\n" +
				"ALTER TABLE items SET SCHEMA other;\nDROP TABLE other.items;",
			wantErrors: []string{"cannot drop table items because view v reads it. Drop the view first or write CASCADE"},
		},
		{
			name:   "DuckDB keeps the view when a table of the name in another schema is dropped",
			engine: duckdb.New(),
			migration: "CREATE SCHEMA other;\nCREATE TABLE other.items (id INT);\nCREATE TABLE items (id INT);\n" +
				"CREATE VIEW v AS SELECT id FROM other.items;\nDROP TABLE items;",
		},
		{
			name:   "DuckDB keeps the view when a table of the name of its CTE is renamed",
			engine: duckdb.New(),
			migration: "CREATE TABLE items (id INT);\nCREATE TABLE things (id INT);\n" +
				"CREATE VIEW v AS WITH items AS (SELECT id FROM things) SELECT id FROM items;\nALTER TABLE items RENAME TO items2;",
		},
		{
			name:       "MySQL breaks the view when the table it reads moves to another database",
			engine:     mysql.New(),
			migration:  "CREATE DATABASE other;\nCREATE TABLE items (id INT);\nCREATE VIEW v AS SELECT id FROM items;\nRENAME TABLE items TO other.items;",
			wantBroken: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(testCase.engine, namespace.Default())
			diagnostics := applyMigration(t, builder, "migration.sql", testCase.migration, 0)

			if len(testCase.wantErrors) == 0 {
				require.Empty(t, diagnostics)
			} else {
				require.Equal(t, testCase.wantErrors, diagnosticMessages(diagnostics))
			}
			view := builder.Catalogue().LookupView("", "v")
			require.NotNil(t, view)
			require.Equal(t, testCase.wantBroken, view.Broken != "", view.Broken)
		})
	}
}

func TestRenamingMovingOrDroppingAViewAnotherViewReadsFollowsTheEngineRule(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		engine     dialect.DialectPort
		name       string
		migration  string
		wantErrors []string
		wantBroken bool
	}{
		{
			name:   "PostgreSQL keeps the view reading a view renamed and moved, and refuses to drop it",
			engine: postgres.New(),
			migration: "CREATE VIEW base AS SELECT 1 AS x;\nCREATE VIEW v AS SELECT x FROM base;\nALTER VIEW base RENAME TO base2;\n" +
				"CREATE SCHEMA other;\nALTER VIEW base2 SET SCHEMA other;\nCREATE VIEW base AS SELECT 2 AS x;\nDROP VIEW base;\n" +
				"DROP VIEW other.base2;",
			wantErrors: []string{"cannot drop view base2 because view v reads it. Drop the view first or write CASCADE"},
		},
		{
			name:   "CockroachDB refuses to rename, move or drop a view another view reads",
			engine: cockroachdb.New(),
			migration: "CREATE SCHEMA other;\nCREATE VIEW base AS SELECT 1 AS x;\nCREATE VIEW v AS SELECT x FROM base;\n" +
				"ALTER VIEW base RENAME TO base2;\nALTER VIEW base SET SCHEMA other;\nDROP VIEW base;",
			wantErrors: []string{
				"cannot rename view base because view v reads it", "cannot move view base to schema other because view v reads it",
				"cannot drop view base because view v reads it. Drop the view first or write CASCADE",
			},
		},
		{
			name:       "DuckDB breaks the view reading a view renamed",
			engine:     duckdb.New(),
			migration:  "CREATE VIEW base AS SELECT 1 AS x;\nCREATE VIEW v AS SELECT x FROM base;\nALTER VIEW base RENAME TO base2;",
			wantBroken: true,
		},
		{
			name:   "DuckDB mends the view once a relation of the old name exists again",
			engine: duckdb.New(),
			migration: "CREATE VIEW base AS SELECT 1 AS x;\nCREATE VIEW v AS SELECT x FROM base;\nALTER VIEW base RENAME TO base2;\n" +
				"CREATE VIEW base AS SELECT 2 AS x;",
		},
		{
			name:       "MySQL breaks the view reading a view renamed",
			engine:     mysql.New(),
			migration:  "CREATE VIEW base AS SELECT 1 AS x;\nCREATE VIEW v AS SELECT x FROM base;\nRENAME TABLE base TO base2;",
			wantBroken: true,
		},
		{
			name:   "MySQL refuses to move a view to another database",
			engine: mysql.New(),
			migration: "CREATE DATABASE other;\nCREATE VIEW base AS SELECT 1 AS x;\nCREATE VIEW v AS SELECT x FROM base;\n" +
				"RENAME TABLE base TO other.base;",
			wantErrors: []string{"cannot move view base to another database, as the engine keeps a view in the database that holds it"},
		},
		{
			name:       "ClickHouse breaks the view reading a view renamed",
			engine:     clickhouse.New(),
			migration:  "CREATE VIEW base AS SELECT 1 AS x;\nCREATE VIEW v AS SELECT x FROM base;\nRENAME TABLE base TO base2;",
			wantBroken: true,
		},
		{
			name:       "SQLite cannot rename a view",
			engine:     sqlite.New(),
			migration:  "CREATE VIEW base AS SELECT 1 AS x;\nCREATE VIEW v AS SELECT x FROM base;\nALTER TABLE base RENAME TO base2;",
			wantErrors: []string{"table base not found in schema main, temp"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			builder := newCatalogueBuilder(testCase.engine, namespace.Default())
			diagnostics := applyMigration(t, builder, "migration.sql", testCase.migration, 0)

			if len(testCase.wantErrors) == 0 {
				require.Empty(t, diagnostics)
			} else {
				require.Equal(t, testCase.wantErrors, diagnosticMessages(diagnostics))
			}
			view := builder.Catalogue().LookupView("", "v")
			require.NotNil(t, view)
			require.Equal(t, testCase.wantBroken, view.Broken != "", view.Broken)
		})
	}
}
