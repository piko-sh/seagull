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

import "seagull.sh/seagull/internal/dialect"

// RefusesTakenName reports whether the engine refuses an object under a name an object of
// another kind holds.
//
// Tables, views and sequences share one namespace on PostgreSQL. A table or view also
// gives its row type its name, so a type and a table or view refuse each other's name. A
// sequence refuses a type's name, though a type may take a sequence's (PostgreSQL 18). On
// CockroachDB 26.4 tables, views, sequences and types share one namespace.
//
// Takes created (dialect.ObjectKind) which is the kind of the object created.
// Takes held (dialect.ObjectKind) which is the kind of the object holding the name.
//
// Returns bool which is true when the engine refuses the statement.
func (engine *Dialect) RefusesTakenName(created, held dialect.ObjectKind) bool {
	if created == held {
		return false
	}
	if engine.settings.SharedObjectNamespace {
		return true
	}
	return created != dialect.ObjectType || held != dialect.ObjectSequence
}
