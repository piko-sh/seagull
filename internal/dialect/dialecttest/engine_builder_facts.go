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
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/directive/syntax"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/sqlmodel"
)

// builderQueries are runtime builder queries over the fixture's table, %s standing for
// it. One picks its own rows, which the builder reads from a derived table, and the other
// is a compound one, which a dialect whose trailing clauses bind to the last branch
// wraps.
var builderQueries = []string{
	"-- sgl.query(name: FirstTwo, command: many, dynamic: runtime)\nSELECT id FROM %s ORDER BY id LIMIT 2;",
	"-- sgl.query(name: Ends, command: many, dynamic: runtime)\nSELECT id FROM %s WHERE id = 1 UNION ALL SELECT id FROM %s WHERE id = 3;",
}

// checkBuilderTemplates checks runtime builder templates against the engine. Each
// template, rendered with no condition, order or page added, returns the rows the query
// as written returns, and its count template counts them.
//
// The engine decides, so the check needs no knowledge of when or how the builder wraps a
// statement. It is skipped when the fixture gives no dialect or no migration.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database, its table and the dialect.
func checkBuilderTemplates(t *testing.T, fixture *EngineFixture) {
	t.Helper()

	if dialect.Unwrap(fixture.Dialect) == nil || strings.TrimSpace(fixture.Migration) == "" {
		t.Skip("the fixture gives no dialect or no migration to build runtime builder queries with")
	}
	queries := builderTemplates(t, fixture)
	if len(queries) == 0 {
		t.Fatal("the generator built no runtime builder query to check")
	}
	wrapped := 0
	for _, query := range queries {
		if checkBuilderTemplate(t, fixture, query) {
			wrapped++
		}
	}
	if wrapped == 0 {
		t.Error("no runtime builder template rendered other SQL than its query wrote, so the check compared nothing the builder changes")
	}
}

// builderTemplates analyses builderQueries with the fixture's dialect over its table.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the dialect and the migration.
//
// Returns []*sqlmodel.AnalysedQuery which holds the runtime builder queries the generator
// analysed, leaving out any it refused.
func builderTemplates(t *testing.T, fixture *EngineFixture) []*sqlmodel.AnalysedQuery {
	t.Helper()

	files := fstest.MapFS{"migrations/001_table.up.sql": &fstest.MapFile{Data: []byte(fixture.Migration + ";\n")}}
	for index, query := range builderQueries {
		text := strings.ReplaceAll(query, "%s", fixture.Table)
		files[fmt.Sprintf("queries/%03d.sql", index)] = &fstest.MapFile{Data: []byte(text + "\n")}
	}
	generator, err := app.New(dialect.Unwrap(fixture.Dialect), app.WithLogger(slog.New(slog.DiscardHandler)))
	if err != nil {
		t.Fatalf("creating the generator: %v", err)
	}
	report, err := generator.Preflight(t.Context(), app.Input{
		AnalysisInput: app.AnalysisInput{Migrations: files, Queries: nil, MigrationDir: "migrations", QueryDir: "queries", ExternalSchemas: nil, ExternalSchemaDir: ""},
		Package:       templatePackage,
		PackagePath:   "",
	})
	if err != nil {
		t.Fatalf("analysing the runtime builder queries: %v", err)
	}
	return slices.DeleteFunc(slices.Clone(report.Queries), func(query *sqlmodel.AnalysedQuery) bool { return !query.DynamicRuntime })
}

// checkBuilderTemplate runs one runtime builder template and the query as written on the
// engine and compares what they return.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database.
// Takes query (*sqlmodel.AnalysedQuery) which is the runtime builder query.
//
// Returns bool which is true when the template's SQL differs from the query's.
func checkBuilderTemplate(t *testing.T, fixture *EngineFixture, query *sqlmodel.AnalysedQuery) bool {
	t.Helper()

	info := &fixture.Info
	lexicon := syntax.Lexicon{LinePrefix: info.Comments.LinePrefix, Rules: info.Lexical}
	written := bareStatement(syntax.StripDirectives(query.SQL, lexicon, namespace.Default()))
	rendered, err := renderTemplate(info, query)
	if err != nil {
		t.Errorf("%s: the template does not render: %v", query.Name, err)
		return false
	}
	templateSQL := bareStatement(rendered.SQL)
	want := sortedIdentifiers(selectIdentifiers(t, fixture, written))
	if got := sortedIdentifiers(selectIdentifiers(t, fixture, templateSQL)); !slices.Equal(got, want) {
		t.Errorf("%s: the template %q returned %v, but the query %q returns %v", query.Name, templateSQL, got, written, want)
	}
	if query.CountTemplate != nil {
		checkBuilderCount(t, fixture, query, int64(len(want)))
	}
	return templateSQL != written
}

// checkBuilderCount runs a runtime builder's count template on the engine and compares
// the count with the rows the query returns.
//
// Takes t (*testing.T) which reports test failures.
// Takes fixture (*EngineFixture) which supplies the database and the Info.
// Takes query (*sqlmodel.AnalysedQuery) which holds the count template.
// Takes want (int64) which is how many rows the query returns.
func checkBuilderCount(t *testing.T, fixture *EngineFixture, query *sqlmodel.AnalysedQuery, want int64) {
	t.Helper()

	renderer := templateRenderer(&fixture.Info, query)
	rendered, err := emitkit.Render(*query.CountTemplate, renderer)
	if err != nil {
		t.Errorf("%s: the count template does not render: %v", query.Name, err)
		return
	}
	countSQL := bareStatement(rendered.SQL)
	if got := selectIdentifiers(t, fixture, countSQL); !slices.Equal(got, []int64{want}) {
		t.Errorf("%s: the count template %q returned %v, but the query returns %d rows", query.Name, countSQL, got, want)
	}
}

// bareStatement trims the white space and the terminator around a statement.
//
// Takes sql (string) which is the statement.
//
// Returns string which is the statement without them.
func bareStatement(sql string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
}

// sortedIdentifiers sorts identifiers, since a derived table's rows come in no set order.
//
// Takes identifiers ([]int64) which are the identifiers.
//
// Returns []int64 which is a sorted copy.
func sortedIdentifiers(identifiers []int64) []int64 {
	sorted := slices.Clone(identifiers)
	slices.Sort(sorted)
	return sorted
}
