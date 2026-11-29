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

package mysql

import "seagull.sh/seagull/internal/dialect"

// RefusesTakenName reports whether the engine refuses an object under a name an object of
// another kind holds. A MariaDB sequence is a table, so a sequence and a table or view
// refuse each other's name (error 1050).
//
// Takes created (dialect.ObjectKind) which is the kind of the object created.
// Takes held (dialect.ObjectKind) which is the kind of the object holding the name.
//
// Returns bool which is true when the engine refuses the statement.
func (engine *Dialect) RefusesTakenName(created, held dialect.ObjectKind) bool {
	if !engine.settings.Sequences || created == held {
		return false
	}
	return created == dialect.ObjectSequence || held == dialect.ObjectSequence
}
