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

package schema_source_sqlite

import (
	"database/sql"

	"seagull.sh/seagull/internal/catalogue"
	internaldialect "seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/schema/sqlite"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/schema"
)

// New creates a source that reads the main schema of a live SQLite database.
//
// BuildCatalogue fails for a nil database or a zero dialect.
//
// Takes database (*sql.DB) which provides a connection pool owned by the caller.
// Takes engine (dialect.Dialect) which replays CREATE statements and must match the
// generator's SQLite dialect.
//
// Returns schema.SchemaSourcePort which reads the catalogue from the database.
func New(database *sql.DB, engine dialect.Dialect) schema.SchemaSourcePort {
	return catalogue.NewDDLSource(internaldialect.Unwrap(engine), sqlite.New(database))
}
