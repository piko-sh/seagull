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

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/schema/internal/rowscan"
)

const (
	// ScriptName names the DDL a live database states in diagnostics.
	ScriptName = "sqlite_master"

	// statementSeparator ends each statement of the script. The newline before the semicolon
	// keeps it out of a line comment a statement ends with.
	statementSeparator = "\n;\n"

	// schemaStatementsQuery selects the CREATE statements SQLite keeps for the main schema's
	// tables, virtual tables, indexes and views, tables first, then indexes, then views,
	// each in the order SQLite created them.
	//
	// SQLite's own sqlite_ objects and the shadow tables a virtual table keeps its data in
	// are left out, with their indexes, as are the indexes SQLite makes for keys, which have
	// no statement. Triggers are left out as they change no relation's row type. The
	// underscore is escaped because LIKE otherwise treats it as a single-character wildcard
	// and would also leave out user tables such as "sqliteapp".
	schemaStatementsQuery = `SELECT master.sql
		FROM sqlite_master AS master
		LEFT JOIN pragma_table_list AS list ON list."schema" = 'main' AND list.name = master.tbl_name
		WHERE master.sql IS NOT NULL AND master."type" IN ('table', 'index', 'view')
		AND master.name NOT LIKE 'sqlite\_%' ESCAPE '\' AND master.tbl_name NOT LIKE 'sqlite\_%' ESCAPE '\'
		AND (list."type" IS NULL OR list."type" <> 'shadow')
		ORDER BY CASE master."type" WHEN 'table' THEN 0 WHEN 'index' THEN 1 ELSE 2 END, master.rowid`
)

var (
	// ErrNotConfigured reports that the source was created without a database connection and
	// so cannot read the schema.
	ErrNotConfigured = errors.New("sqlite catalogue source not configured")
)

// Source reads the CREATE statements stored in sqlite_master for replay by the SQLite
// dialect.
type Source struct {
	// database is the SQLite connection the statements are read from.
	database *sql.DB
}

var _ schema.DDLReaderPort = (*Source)(nil)

// New creates a source that reads a live SQLite database's schema statements.
//
// Takes database (*sql.DB) which is the connection pool to query.
//
// Returns *Source which is ready to read the schema.
func New(database *sql.DB) *Source {
	return &Source{database: database}
}

// SchemaDescription identifies the live schema in diagnostics.
//
// Returns string which names the source.
func (*Source) SchemaDescription() string { return "the schema source" }

// ReadDDL reads the main schema's CREATE statements, in an order that replays them.
//
// Returns []schema.DDLScript which holds one script, named ScriptName, of the statements.
// Returns error when the source lacks a database (wrapping ErrNotConfigured), when the
// query fails, or when ctx ends, in which case it wraps the context's error and cause.
func (provider *Source) ReadDDL(ctx context.Context, _ schema.OpenFiles) ([]schema.DDLScript, error) {
	if provider.database == nil {
		return nil, fmt.Errorf("reading the schema: %w", ErrNotConfigured)
	}
	statements, err := rowscan.Strings(ctx, provider.database, schemaStatementsQuery)
	if err != nil {
		return nil, rowscan.WithCause(ctx, fmt.Errorf("reading the schema statements: %w", err))
	}
	var script strings.Builder
	for _, statement := range statements {
		script.WriteString(statement)
		script.WriteString(statementSeparator)
	}
	return []schema.DDLScript{{Name: ScriptName, Text: script.String()}}, nil
}
