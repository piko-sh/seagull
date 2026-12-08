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

package harness

import (
	"regexp"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/internal/testkit/fuzzaccept"
)

const (
	// seagullStricter is a statement Seagull refuses and the server accepts.
	seagullStricter acceptanceDirection = iota

	// seagullLaxer is a statement Seagull accepts and the server refuses.
	seagullLaxer
)

// acceptanceDirection says which side refuses a statement the other accepts.
type acceptanceDirection int

// acceptanceDifference is an intentional, documented difference between Seagull and a
// server.
type acceptanceDifference struct {
	// matches selects the statements the difference covers.
	matches func(statement string) bool

	// reason explains why the difference is intended.
	reason string

	// engines lists the engines it applies to.
	engines []string

	// direction says which side refuses.
	direction acceptanceDirection
}

var (
	// everyEngine lists every engine the harness runs.
	everyEngine = []string{
		engineprofile.SQLite, engineprofile.Postgres, engineprofile.TimescaleDB, engineprofile.CockroachDB, engineprofile.DuckDB,
		engineprofile.MySQL, engineprofile.MariaDB, engineprofile.ClickHouse,
	}

	// postgresFamily lists the engines that speak PostgreSQL's SQL.
	postgresFamily = []string{engineprofile.Postgres, engineprofile.TimescaleDB, engineprofile.CockroachDB}

	// queryHeads lists the CREATE TABLE heads the seeds write before AS.
	queryHeads = []string{"CREATE TABLE t", "CREATE TABLE t ENGINE = Memory"}
)

// acceptanceDifferences lists the intentional differences between Seagull and the
// servers.
var acceptanceDifferences = []acceptanceDifference{
	{
		engines: everyEngine, direction: seagullLaxer, matches: startsWith(`SET\b`),
		reason: "Seagull runs a SET statement as written, without analysing it, so it cannot see what follows SET",
	},
	{
		engines: everyEngine, direction: seagullLaxer, matches: startsWith(`CREATE VIEW\b`),
		reason: "Seagull runs a CREATE VIEW in a query file as written; it analyses only the query of a CREATE TABLE ... AS",
	},
	{
		engines: everyEngine, direction: seagullLaxer, matches: createTableHeadChanged,
		reason: "Seagull runs a CREATE TABLE in a query file as written; it analyses only the query that follows AS, not the definition before it",
	},
	{
		engines: []string{engineprofile.ClickHouse}, direction: seagullLaxer, matches: startsWith(`CREATE\b`),
		reason: "Seagull runs a ClickHouse CREATE statement as written, without analysing the query of a CREATE TABLE ... AS",
	},
	{
		engines: []string{engineprofile.ClickHouse}, direction: seagullStricter, matches: startsWith(`CREATE\b.*\{p\d+:`),
		reason: "a ClickHouse server substitutes query parameters before it reads a statement, so it takes them in a CREATE statement, " +
			"where Seagull, which leaves ClickHouse CREATE statements unanalysed, binds none",
	},
	{
		engines: []string{engineprofile.ClickHouse}, direction: seagullStricter, matches: contains(`(* EXCEPT`),
		reason: "Seagull does not support ClickHouse column matchers in an INSERT column list",
	},
	{
		engines: postgresFamily, direction: seagullStricter, matches: startsWith(`CREATE VIEW\b.*\$\d`),
		reason: "a PostgreSQL server parses a CREATE VIEW without analysing it when it prepares the statement, and refuses its " +
			"parameters only when it runs (there is no parameter $1); Seagull refuses them up front",
	},
	{
		engines: []string{engineprofile.MariaDB}, direction: seagullStricter, matches: startsWith(`INSERT\b.*\bSELECT\b`),
		reason: "MariaDB checks the column count of an INSERT ... SELECT only when it runs the statement (error 1136), so its " +
			"prepare takes a count Seagull refuses",
	},
	{
		engines: []string{engineprofile.ClickHouse}, direction: seagullStricter, matches: contains("(id,) VALUES ()"),
		reason: "the ClickHouse Values reader takes an empty row for a one-column list and fills it with defaults, which " +
			"Seagull, reading a row as a list of values, refuses as a row without one",
	},
	{
		engines: []string{engineprofile.ClickHouse}, direction: seagullLaxer, matches: startsWith(`INSERT\b.*\bSETTINGS\b.*\bDEFAULT VALUES`),
		reason: "Seagull scans an INSERT's SETTINGS list up to its rows rather than reading it setting by setting, so a word " +
			"between the last setting and VALUES goes unnoticed",
	},
	{
		engines: postgresFamily, direction: seagullLaxer, matches: startsWith(`INSERT INTO c \(id, v\) SELECT$`),
		reason: "Seagull's INSERT width check cannot tell a query with an empty select list from one whose columns it could " +
			"not resolve, so it leaves INSERT ... SELECT with nothing selected to the server",
	},
	{
		engines: []string{engineprofile.DuckDB}, direction: seagullStricter, matches: contains("? 1"),
		reason: "DuckDB reads a number after ? as the parameter's position even with a space between them, which Seagull's " +
			"shared placeholder reader does not, so it refuses the statement",
	},
	{
		engines: postgresFamily, direction: seagullLaxer, matches: startsWith(`(TABLE|SELECT \* FROM) a UNION (TABLE|SELECT \* FROM) b\b`),
		reason: "Seagull does not check that the branches of a compound query have compatible column types, which these servers " +
			"refuse for text against bigint",
	},
}

// allowedDifference finds the intentional difference that covers a disagreement.
//
// Takes engine (string) which names the engine.
// Takes verdict (*acceptanceVerdict) which is the disagreement.
//
// Returns string which is the difference's reason, or empty when none covers it.
func allowedDifference(engine string, verdict *acceptanceVerdict) string {
	for index := range acceptanceDifferences {
		difference := &acceptanceDifferences[index]
		if difference.direction == verdict.direction() && slices.Contains(difference.engines, engine) &&
			difference.matches(verdict.candidate.SQL) {
			return difference.reason
		}
	}
	return ""
}

// startsWith matches statements that open with a pattern.
//
// Takes pattern (string) which is the regular expression.
//
// Returns func(string) bool which matches the statements.
func startsWith(pattern string) func(string) bool {
	expression := regexp.MustCompile(`^` + pattern)
	return expression.MatchString
}

// contains matches statements that hold some text.
//
// Takes text (string) which is the text.
//
// Returns func(string) bool which matches the statements.
func contains(text string) func(string) bool {
	return func(statement string) bool { return strings.Contains(statement, text) }
}

// createTableHeadChanged matches a CREATE TABLE whose text before the AS of its query
// differs from the seeds', or that has no such query.
//
// Takes statement (string) which is the statement.
//
// Returns bool which is true for a changed or missing head.
func createTableHeadChanged(statement string) bool {
	if !strings.HasPrefix(statement, "CREATE TABLE") {
		return false
	}
	query, found := fuzzaccept.CreateQuery(statement)
	if !found {
		return true
	}
	head := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(statement, query)), "AS"))
	return !slices.Contains(queryHeads, head)
}
