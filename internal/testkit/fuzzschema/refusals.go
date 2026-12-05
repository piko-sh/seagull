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

package fuzzschema

import (
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

const (
	// featureNameClash covers a statement MySQL refuses because a check or foreign key name
	// it generates, or a table rename renames, is one another constraint holds.
	featureNameClash = "operation/generated-name-clash"

	// flagLookalike names a MySQL check or foreign key as MySQL would name another table's.
	flagLookalike = 2

	// lookalikeNumbers bounds the number a lookalike name ends with.
	lookalikeNumbers = 2

	// reasonPerTableNames explains engines whose generated names cannot clash across tables.
	reasonPerTableNames = "Only MySQL names checks and foreign keys per database and refuses a generated name another constraint holds."

	// mysqlDuplicateCheck is the error MySQL raises for a check name the database holds.
	mysqlDuplicateCheck = "3822"

	// mysqlDuplicateForeignKey is the error MySQL raises for a foreign key name the database
	// holds.
	mysqlDuplicateForeignKey = "1826"
)

// Refusal is the statement the engine refuses, which ends a history.
type Refusal struct {
	// Code is the engine's error code.
	Code string

	// Name is the constraint name the statement clashes on.
	Name string

	// Migration is the one-based number of the migration holding the statement, always the
	// last.
	Migration int
}

// lookalikeName spells a name MySQL generates for a check or foreign key of a table of
// the rename pool, so a later unnamed constraint of that table may clash with it.
//
// Takes kind (constraintKind) which is kindCheck or kindForeign.
// Takes chosen (choice) which picks the table and the number.
//
// Returns string which is the name.
func lookalikeName(kind constraintKind, chosen choice) string {
	infix := mysqlCheckInfix
	if kind == kindForeign {
		infix = mysqlForeignKeyInfix
	}
	return renamePool[chosen.extra%len(renamePool)] + infix + strconv.Itoa(1+chosen.variant%lookalikeNumbers)
}

// lookalike reports whether an operation names its MySQL check or foreign key after
// another table's generated names.
//
// Takes chosen (choice) which holds the flags.
//
// Returns bool which is true for a lookalike name.
func (state *history) lookalike(chosen choice) bool {
	return state.engine == engineprofile.MySQL && chosen.flag(flagLookalike)
}

// clash finds two checks, or two foreign keys, of the database that share a name, which
// MySQL refuses. Other engines name them per table or per kind of object the model keeps
// apart.
//
// Returns *Refusal which holds the error and the name, or nil when the names are
// distinct.
func (state *history) clash() *Refusal {
	if state.engine != engineprofile.MySQL {
		return nil
	}
	checks, foreign := map[string]bool{}, map[string]bool{}
	for _, table := range state.relations {
		for _, name := range table.checks {
			if claim(checks, name) {
				return &Refusal{Code: mysqlDuplicateCheck, Name: name, Migration: 0}
			}
		}
		for _, key := range table.foreign {
			if claim(foreign, key.name) {
				return &Refusal{Code: mysqlDuplicateForeignKey, Name: key.name, Migration: 0}
			}
		}
	}
	return nil
}

// claim records a name, which MySQL compares without case.
//
// Takes taken (map[string]bool) which holds the names so far.
// Takes name (string) which is the name.
//
// Returns bool which is true when the name was already taken.
func claim(taken map[string]bool, name string) bool {
	folded := strings.ToLower(name)
	if taken[folded] {
		return true
	}
	taken[folded] = true
	return false
}
