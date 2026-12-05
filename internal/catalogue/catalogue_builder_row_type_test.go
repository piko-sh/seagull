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

	"seagull.sh/seagull/internal/dialect/cockroachdb"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/sqlmodel"
)

func TestRecordColumnUsesTheFirstVisibleRowType(t *testing.T) {
	t.Parallel()
	for _, table := range []string{
		"CREATE TABLE early.item (v integer NOT NULL);",
		"CREATE VIEW early.item AS SELECT 1::integer AS v;",
		"CREATE MATERIALIZED VIEW early.item AS SELECT 1::integer AS v;",
	} {
		t.Run(table, func(t *testing.T) {
			t.Parallel()
			catalogue := replayMigrationsWith(t, postgres.New(),
				"CREATE SCHEMA early; CREATE SCHEMA late;", table,
				"CREATE TYPE late.item AS ENUM ('other'); SET search_path TO early, late;"+
					"CREATE TABLE public.holder (bare item, named early.item, other late.item);")
			columns := catalogue.Schemas["public"].Tables["holder"].Columns
			require.Len(t, columns, 3)
			for _, i := range []int{0, 1} {
				require.Equal(t, sqlmodel.TypeCategoryComposite, columns[i].SQLType.Category)
				require.Equal(t, "early", columns[i].SQLType.Schema)
				require.Equal(t, "item", columns[i].SQLType.EngineName)
			}
			require.Equal(t, sqlmodel.TypeCategoryEnum, columns[2].SQLType.Category)
			require.Equal(t, "late", columns[2].SQLType.Schema)
		})
	}
}

func TestStoredRecordColumnsFollowTheirOwner(t *testing.T) {
	t.Parallel()
	for _, source := range []struct{ kind, definition string }{
		{"TABLE", "(v integer NOT NULL)"}, {"VIEW", "AS SELECT 1::integer AS v"},
		{"MATERIALIZED VIEW", "AS SELECT 1::integer AS v"},
	} {
		t.Run(source.kind, func(t *testing.T) {
			t.Parallel()
			builder := newCatalogueBuilder(postgres.New(), namespace.Default())
			apply := func(sql string) { t.Helper(); require.Empty(t, applyMigration(t, builder, "schema.sql", sql, 0)) }
			apply("CREATE SCHEMA early; CREATE SCHEMA late; CREATE SCHEMA moved; CREATE " + source.kind + " early.item " + source.definition + ";")
			apply("SET search_path TO early, late; CREATE TABLE late.holder(bare item, named early.item, keep integer);")
			apply("ALTER " + source.kind + " early.item RENAME TO renamed; ALTER " + source.kind + " early.renamed SET SCHEMA moved;")
			holder := builder.Catalogue().LookupTable("late", "holder")
			require.Len(t, holder.Columns, 3)
			for _, col := range holder.Columns[:2] {
				require.Equal(t, "moved", col.SQLType.Schema)
				require.Equal(t, "renamed", col.SQLType.EngineName)
			}
			problems := applyMigration(t, builder, "schema.sql", "DROP "+source.kind+" moved.renamed;", 0)
			require.Len(t, problems, 1)
			require.Contains(t, problems[0].Message, "depends on it")
			require.Len(t, holder.Columns, 3)
			apply("DROP " + source.kind + " moved.renamed CASCADE;")
			require.Len(t, holder.Columns, 1)
			require.Equal(t, "keep", holder.Columns[0].Name)
		})
	}
}

func TestStoredRecordColumnsRefuseCyclesWithoutChangingEarlierColumns(t *testing.T) {
	t.Parallel()
	catalogue, problems := replayPostgresMigrations(t,
		"CREATE TABLE public.fresh (self public.fresh);",
		"CREATE TABLE public.first (v integer);",
		"ALTER TABLE public.first ADD COLUMN self public.first;",
		"CREATE TABLE public.second (item public.first);",
		"ALTER TABLE public.first ADD COLUMN second public.second;")
	require.Len(t, problems, 3)
	require.Contains(t, problems[0].Message, "does not exist")
	for _, problem := range problems[1:] {
		require.Contains(t, problem.Message, "member of itself")
	}
	require.Nil(t, catalogue.LookupTable("public", "fresh"))
	require.Len(t, catalogue.LookupTable("public", "first").Columns, 1)
	require.Len(t, catalogue.LookupTable("public", "second").Columns, 1)
}

func TestCockroachDBRefusesStoredRecordColumns(t *testing.T) {
	t.Parallel()
	builder := newCatalogueBuilder(cockroachdb.New(), namespace.Default())
	for _, sql := range []string{
		"CREATE SCHEMA early; CREATE SCHEMA late; CREATE TABLE early.item(v integer);",
		"CREATE TYPE late.item AS ENUM ('later'); SET search_path TO early, late;",
		"CREATE TABLE late.good (item late.item);",
	} {
		require.Empty(t, applyMigration(t, builder, "schema.sql", sql, 0))
	}
	for _, sql := range []string{"CREATE TABLE late.bad(item item);", "ALTER TABLE late.good ADD COLUMN extra early.item;"} {
		problems := applyMigration(t, builder, "schema.sql", sql, 0)
		require.Len(t, problems, 1)
		require.Contains(t, problems[0].Message, "cannot use table record type early.item")
	}
	require.Nil(t, builder.Catalogue().LookupTable("late", "bad"))
	require.Nil(t, builder.Catalogue().FindColumn("late", "good", "extra"))
	require.NotNil(t, builder.Catalogue().FindColumn("late", "good", "item"))
}
