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

package pipeline

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/fakedialect"
)

type statedDDL struct {
	err  error
	text string
}

func (source statedDDL) ReadDDL(context.Context, schema.OpenFiles) ([]schema.DDLScript, error) {
	return []schema.DDLScript{{Name: "sqlite_master", Text: source.text}}, source.err
}

func (statedDDL) SchemaDescription() string { return "the schema source" }

func TestASchemaStatedAsDDLIsReplayedAsMigrationsAre(t *testing.T) {
	t.Parallel()

	source := statedDDL{err: nil, text: `CREATE TABLE sgl_migrations (version INTEGER PRIMARY KEY)
;
CREATE TABLE items (id INTEGER PRIMARY KEY, price INTEGER NOT NULL)
;
CREATE VIEW priced AS SELECT id, doubled(price) AS twice FROM items
;
`}
	generator, err := New(Config{Dialect: sqlite.New(), Emitter: &fakedialect.Emitter{}, SchemaDDL: source,
		RuntimeTables: []string{"sgl_migrations"},
		CustomFunctions: []sqlmodel.CustomFunctionConfig{{Name: "doubled", ReturnType: "bigint", Nullable: "never_null",
			DataAccess: "", Arguments: []string{"bigint"}, MinArguments: 0, IsAggregate: false, IsVariadic: false}}})
	require.NoError(t, err)

	catalogue, diagnostics, err := generator.Catalogue(t.Context(), oneQueryRequest())
	require.NoError(t, err)
	assert.Empty(t, diagnostics, "the custom function is in place while the view is replayed")
	assert.Nil(t, catalogue.LookupTable("", "sgl_migrations"), "a runtime table is left out")
	items := catalogue.LookupTable("", "items")
	require.NotNil(t, items)
	assert.Equal(t, sqlmodel.MigrationOrigin{}, items.Origin)
	priced := catalogue.LookupView("", "priced")
	require.NotNil(t, priced)
	require.Len(t, priced.Columns, 2)
	assert.Equal(t, "bigint", priced.Columns[1].SQLType.EngineName)
	assert.False(t, priced.Columns[1].Nullable)
}

func TestASchemaSourceWhoseDDLCannotBeReadFails(t *testing.T) {
	t.Parallel()

	unreadable := errors.New("the database is locked")
	generator, err := New(Config{Dialect: sqlite.New(), Emitter: &fakedialect.Emitter{}, SchemaDDL: statedDDL{err: unreadable, text: ""}})
	require.NoError(t, err)

	_, _, err = generator.Catalogue(t.Context(), oneQueryRequest())
	require.ErrorIs(t, err, unreadable)
}
