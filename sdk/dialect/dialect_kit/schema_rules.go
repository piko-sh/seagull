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

package dialect_kit

import (
	dialectport "seagull.sh/seagull/internal/dialect"
)

type (
	// NameScope is what a SchemaRules strategy may ask of the catalogue it names objects in.
	NameScope = dialectport.NameScope

	// ConstraintNamer names the constraints one statement adds to one table. It carries the
	// numbering an engine keeps across the statement, such as MySQL's t_ibfk_N.
	ConstraintNamer = dialectport.ConstraintNamer

	// SchemaRules defines how a dialect names constraints and indexes and detects name
	// conflicts.
	SchemaRules = dialectport.SchemaRules

	// UnnamedSchemaRules is the SchemaRules of an engine whose unnamed constraints and
	// indexes have no name a statement can drop them by, as in SQLite, DuckDB and
	// ClickHouse. Only a materialised view may carry an index.
	UnnamedSchemaRules = dialectport.UnnamedSchemaRules

	// DDLRules lists the facts of how an engine applies DDL to its schema.
	//
	// The catalogue builder reads them once from Info.DDL. The zero value is an engine that
	// does none of these things.
	DDLRules = dialectport.DDLRules
)
