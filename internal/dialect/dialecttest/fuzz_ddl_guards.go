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

package dialecttest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/engineprofile"
)

// guardedDDLModel selects a bounded grammar inside FuzzGenerate's existing string pair.
const guardedDDLModel = "guarded-ddl/v1"

const (
	// guardKeep names the original definition.
	guardKeep = "guard_keep"

	// guardFresh names an object the guarded statement creates because it is missing.
	guardFresh = "guard_fresh"
)

const (
	// guardedExisting guards a second definition of the existing object, which is kept.
	guardedExisting = iota

	// guardedFresh guards the definition of a missing object, which is created.
	guardedFresh

	// invalidGuard writes IF EXISTS, which the creation grammar refuses.
	invalidGuard

	// trailingDDL appends a stray closing parenthesis after an unguarded definition.
	trailingDDL

	// ddlGuardVariants counts the clause variants above.
	ddlGuardVariants
)

// ddlGuardCases counts the index and view forms of each clause variant.
const ddlGuardCases = 2 * ddlGuardVariants

// guardProbeLine follows the source table and original index or view.
const guardProbeLine = 3

// mysqlGuardViewMajor is the major component of MySQL 9.1, the first guarded-view
// release.
const mysqlGuardViewMajor = 9

// addGuardedDDLSeeds appends the index and view cases after the existing raw SQL corpus.
//
// Takes f (*testing.F) which receives the seeds.
func addGuardedDDLSeeds(f *testing.F) {
	f.Helper()
	for choice := range ddlGuardCases {
		f.Add(guardedDDLModel, string([]byte{byte(choice)}))
	}
}

// ddlGuardCase holds the authored source and the independently expected first definition.
type ddlGuardCase struct {
	// migration is the migration SQL, which holds the source table, the first definition and
	// the guarded statement.
	migration string

	// query is the annotated query that reads the guarded object.
	query string

	// firstColumn is the column the original guard_keep definition selects.
	firstColumn string

	// freshColumn is the column a created guard_fresh definition selects, or empty.
	freshColumn string

	// badTokens lists the tokens a refusal may point at, or nil when the DDL is accepted.
	badTokens []string

	// view is true for a view case and false for an index case.
	view bool
}

// newDDLGuardCase chooses two interchangeable columns, the object kind, and the clause.
// All forms begin with a plain definition.
//
// Each probe changes the indexed/projected column so that replacing an existing
// definition is observable.
//
// Takes info (*dialect.Info) which describes the dialect.
// Takes data (string) which is the fuzz input selecting the case.
//
// Returns ddlGuardCase which holds the migration, the query and the expected outcome.
func newDDLGuardCase(info *dialect.Info, data string) ddlGuardCase {
	var choice byte
	if len(data) > 0 {
		choice = data[0]
	}
	first, second := "left_id", "right_id"
	if len(data) > 1 && data[1]&1 != 0 {
		first, second = second, first
	}
	model := ddlGuardCase{migration: "", query: "", firstColumn: first, freshColumn: "", badTokens: nil, view: choice&1 != 0}
	variant := int(choice>>1) % ddlGuardVariants
	table := "CREATE TABLE guard_source (left_id INTEGER NOT NULL, right_id INTEGER NOT NULL);"
	if info.Name == engineprofile.ClickHouse {
		table = "CREATE TABLE guard_source (left_id Int32, right_id Int32) ENGINE=MergeTree ORDER BY tuple();"
	}
	firstDDL := model.definition(info.Name, "", guardKeep, first)
	name, guard, tail := guardKeep, "IF NOT EXISTS ", ""
	if variant == guardedFresh {
		name = guardFresh
		model.freshColumn = second
	}
	switch variant {
	case invalidGuard:
		guard = "IF EXISTS "
		model.badTokens = []string{"IF", "EXISTS", name}
	case trailingDDL:
		guard, tail = "", " )"
		model.badTokens = []string{")"}
	default:
		if !model.admitsGuard(info) {
			model.badTokens = []string{"IF", "NOT", "EXISTS"}
		}
	}
	model.migration = table + "\n" + firstDDL + ";\n" + model.definition(info.Name, guard, name, second) + tail + ";"
	if !model.view && info.Name == engineprofile.ClickHouse {
		switch variant {
		case guardedExisting:
			model.migration += "\nALTER TABLE guard_source DROP COLUMN " + second + ";"
		case guardedFresh:
			model.migration += "\nDROP INDEX " + name + " ON guard_source;"
		}
	}
	model.query = "-- sgl.query(GuardProbe, many)\nSELECT " + first + " FROM guard_source;"
	if model.view {
		model.query = "-- sgl.query(GuardProbe, many)\nSELECT " + first + " FROM guard_keep;"
	}
	return model
}

// definition renders an index or view with a deliberately distinguishable column.
//
// Takes engine (string) which is the dialect's name.
// Takes guard (string) which is the guard clause with a trailing space, or empty.
// Takes name (string) which names the index or view.
// Takes column (string) which is the indexed or selected column.
//
// Returns string which is the CREATE statement without a terminator.
func (model ddlGuardCase) definition(engine, guard, name, column string) string {
	if model.view {
		return "CREATE VIEW " + guard + name + " AS SELECT " + column + " FROM guard_source"
	}
	statement := "CREATE INDEX " + guard + name + " ON guard_source (" + column + ")"
	if engine == engineprofile.ClickHouse {
		statement += " TYPE minmax GRANULARITY 1"
	}
	return statement
}

// admitsGuard records which native index and view grammar the supported releases accept.
//
// Takes info (*dialect.Info) which describes the dialect and its server version.
//
// Returns bool which is true when the engine accepts IF NOT EXISTS for the object kind.
func (model ddlGuardCase) admitsGuard(info *dialect.Info) bool {
	switch info.Name {
	case engineprofile.Postgres, engineprofile.TimescaleDB:
		return !model.view
	case engineprofile.MySQL:
		return model.view && info.ServerVersion.AtLeast(mysqlGuardViewMajor, 1)
	default:
		return true
	}
}

// problems checks generation, the offending token, and the stored first definition.
//
// Takes info (*dialect.Info) which describes the dialect.
// Takes result (*app.DetailedResult) which is the generation's result.
//
// Returns []string which describes each problem, or nil.
func (model ddlGuardCase) problems(info *dialect.Info, result *app.DetailedResult) []string {
	if len(model.badTokens) > 0 {
		return model.refusalProblems(result)
	}
	if len(result.Result.Diagnostics) > 0 || len(result.Result.Files) == 0 {
		return []string{fmt.Sprintf("guarded DDL should generate files; diagnostics %v", result.Result.Diagnostics)}
	}
	if !model.hasDefinition(result.Catalogue, info.Name, guardKeep, model.firstColumn) {
		return []string{"guarded DDL lost its original " + model.firstColumn + " definition"}
	}
	if model.freshColumn != "" && !model.hasDefinition(result.Catalogue, info.Name, guardFresh, model.freshColumn) {
		return []string{"guarded DDL did not create its fresh " + model.freshColumn + " definition"}
	}
	return nil
}

// hasDefinition verifies the selected column of a publicly observable index or view.
//
// Takes catalogue (*sqlmodel.Catalogue) which is the generated catalogue.
// Takes engine (string) which is the dialect's name.
// Takes name (string) which names the index or view.
// Takes column (string) which is the expected column.
//
// Returns bool which is true when the object selects column, and always true for a
// ClickHouse index.
func (model ddlGuardCase) hasDefinition(catalogue *sqlmodel.Catalogue, engine, name, column string) bool {
	if model.view {
		view := catalogue.LookupView("", name)
		return view != nil && len(view.Columns) == 1 && view.Columns[0].Name == column
	}
	if engine == engineprofile.ClickHouse {
		return true
	}
	table := catalogue.LookupTable("", "guard_source")
	return table != nil && slices.ContainsFunc(table.Indexes, func(index sqlmodel.Index) bool {
		return index.Name == name && slices.Equal(index.Columns, []string{column})
	})
}

// refusalProblems checks that the invalid third line alone prevented file emission.
//
// Takes result (*app.DetailedResult) which is the generation's result.
//
// Returns []string which describes each problem, or nil.
func (model ddlGuardCase) refusalProblems(result *app.DetailedResult) []string {
	diagnostics := result.Result.Diagnostics
	if len(diagnostics) != 1 || len(result.Result.Files) != 0 {
		return []string{fmt.Sprintf("guarded DDL wanted one refusal and zero files; got %d files and %v", len(result.Result.Files), diagnostics)}
	}
	d := diagnostics[0]
	line := model.migration[strings.LastIndexByte(model.migration, '\n')+1:]
	if d.Filename != fuzzMigrationFile || d.Line != guardProbeLine || d.Code != diag.CodeParseError || d.Severity != diag.SeverityError || d.Column < 1 || d.Column > len(line) {
		return []string{fmt.Sprintf("guarded DDL refusal missed its migration statement: %+v", d)}
	}
	if !slices.ContainsFunc(model.badTokens, func(token string) bool { return strings.HasPrefix(line[d.Column-1:], token) }) {
		return []string{fmt.Sprintf("guarded DDL refusal at %d in %q, want one of %v", d.Column, line, model.badTokens)}
	}
	return nil
}
