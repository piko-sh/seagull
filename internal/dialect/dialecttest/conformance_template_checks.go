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
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"iter"
	"log/slog"
	"path"
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/app"
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/directive/syntax"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/namespace"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// templateSpecFile is the file a corpus case declares its custom functions in.
	templateSpecFile = "testspec.json"

	// templateMigrationDirectory is the directory a corpus case keeps its migrations in.
	templateMigrationDirectory = "migrations"

	// templatePackage is the package name the template check generates for.
	templatePackage = "generated"
)

// templateSpec is what the template check reads from a corpus case's testspec.json.
type templateSpec struct {
	// CustomFunctions declares functions the dialect does not know.
	CustomFunctions []sqlmodel.CustomFunctionConfig `json:"customFunctions"`

	// ShouldError marks a case whose generation fails as a whole.
	ShouldError bool `json:"shouldError"`
}

// checkTemplatesRenderTheKeptSQL checks that templates preserve SQL tokens and argument
// counts.
//
// Takes fixture (*Fixture) which supplies the dialect and its corpora.
//
// Returns checkOutcome which holds every problem found.
func checkTemplatesRenderTheKeptSQL(ctx context.Context, _ checkEnvironment, fixture *Fixture) checkOutcome {
	if fixture.Spans == nil || len(fixture.Spans.Corpora) == 0 {
		return notApplicable("the fixture sets no Spans corpora")
	}
	var problems []string
	checked := 0
	for _, files := range fixture.Spans.Corpora {
		for _, caseDirectory := range queryCaseDirectories(files) {
			caseProblems, queries := checkCaseTemplates(ctx, fixture, files, caseDirectory)
			problems = append(problems, caseProblems...)
			checked += queries
		}
	}
	if checked == 0 {
		problems = append(problems, "the span corpora hold no query the generator could analyse")
	}
	return outcomeOf(problems)
}

// queryCaseDirectories lists the directories of a corpus that hold a queries directory.
//
// Takes files (fs.FS) which is the corpus.
//
// Returns []string which holds the case directories, in walk order.
func queryCaseDirectories(files fs.FS) []string {
	var directories []string
	_ = fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr == nil && entry.IsDir() && entry.Name() == queryDirectoryName {
			directories = append(directories, path.Dir(name))
		}
		return nil
	})
	return directories
}

// checkCaseTemplates checks the query templates in one corpus case.
//
// Cases that expect analysis to fail or cannot be analysed are skipped, as are individual
// queries rejected with a slice parameter shape error.
//
// Takes fixture (*Fixture) which supplies the dialect.
// Takes files (fs.FS) which is the corpus.
// Takes caseDirectory (string) which is the case's directory in it.
//
// Returns []string which describes each problem found.
// Returns int which counts the queries whose templates were checked.
func checkCaseTemplates(ctx context.Context, fixture *Fixture, files fs.FS, caseDirectory string) ([]string, int) {
	caseFiles, err := fs.Sub(files, caseDirectory)
	if err != nil {
		return nil, 0
	}
	var specification templateSpec
	if content, readErr := fs.ReadFile(caseFiles, templateSpecFile); readErr == nil {
		_ = json.Unmarshal(content, &specification)
	}
	if specification.ShouldError {
		return nil, 0
	}
	engine := fixture.NewDialect()
	generator, err := app.New(engine, app.WithCustomFunctions(specification.CustomFunctions...), app.WithLogger(slog.New(slog.DiscardHandler)))
	if err != nil {
		return []string{fmt.Sprintf("%s: creating the generator: %v", caseDirectory, err)}, 0
	}
	report, err := generator.Preflight(ctx, app.Input{
		AnalysisInput: app.AnalysisInput{
			Migrations:        caseFiles,
			Queries:           nil,
			MigrationDir:      templateMigrationDirectory,
			QueryDir:          queryDirectoryName,
			ExternalSchemas:   nil,
			ExternalSchemaDir: "",
		},
		Package:     templatePackage,
		PackagePath: "",
	})
	if err != nil {
		return nil, 0
	}
	info := new(engine.Info())
	var problems []string
	refused := refusedQueries(report.Diagnostics, report.Queries)
	checked := 0
	for _, query := range report.Queries {
		if refused[query] {
			continue
		}
		checked++
		problems = append(problems, templateProblems(info, caseDirectory, query)...)
	}
	return problems, checked
}

// refusedQueries identifies queries with a slice parameter shape error (Q055).
//
// Generation rejects those queries before rendering a template. Queries with other
// diagnostics still undergo template checks, which can report a missing template.
//
// Takes diagnostics ([]diag.SourceError) which supplies diagnostic codes and locations.
// Takes queries ([]*sqlmodel.AnalysedQuery) which supplies the SQL and query locations.
//
// Returns map[*sqlmodel.AnalysedQuery]bool which marks queries with a Q055 error on one
// of their lines in the same file.
func refusedQueries(diagnostics []diag.SourceError, queries []*sqlmodel.AnalysedQuery) map[*sqlmodel.AnalysedQuery]bool {
	refused := make(map[*sqlmodel.AnalysedQuery]bool)
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity != diag.SeverityError || diagnostic.Code != diag.CodeSliceParameterShape {
			continue
		}
		for _, query := range queries {
			last := query.Line + strings.Count(query.SQL, "\n")
			if query.Filename == diagnostic.Filename && diagnostic.Line >= query.Line && diagnostic.Line <= last {
				refused[query] = true
			}
		}
	}
	return refused
}

// templateProblems checks that a query template renders and binds its listed arguments.
//
// It checks that rendering preserves the source SQL apart from placeholders, rewritten
// slice null tests and SQL added by the builder.
//
// Takes info (*dialect.Info) which describes the dialect.
// Takes caseDirectory (string) which names the case, for messages.
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns []string which describes each problem found.
func templateProblems(info *dialect.Info, caseDirectory string, query *sqlmodel.AnalysedQuery) []string {
	where := caseDirectory + " query " + query.Name
	if len(query.Template.Segments) == 0 {
		return []string{where + " has no template"}
	}
	rendered, err := renderTemplate(info, query)
	if err != nil {
		return []string{fmt.Sprintf("%s: the template does not render: %v", where, err)}
	}
	renderedTokens, renderedErr := significantTokens(info.Lexical, rendered.SQL)
	kept := keptSQL(info, query)
	keptTokens, keptErr := significantTokens(info.Lexical, kept)
	if renderedErr != nil || keptErr != nil {
		return []string{fmt.Sprintf("%s: the rendered or kept SQL does not read under Info.Lexical", where)}
	}
	var problems []string
	if bound := boundArguments(&info.Placeholders, renderedTokens); bound != len(query.Template.Arguments) {
		problems = append(problems, fmt.Sprintf("%s: %q binds %d arguments, but the template lists %d", where, rendered.SQL, bound,
			len(query.Template.Arguments)))
	}
	if !keepsWritten(query, textTokens(keptTokens), textTokens(renderedTokens)) {
		problems = append(problems, fmt.Sprintf("%s: %q does not read as the kept SQL %q but for its placeholders", where, rendered.SQL, kept))
	}
	problems = append(problems, templateBindingProblems(info, query, rendered, keptTokens, renderedTokens)...)
	return append(problems, templatePreservationProblems(info, query, rendered)...)
}

// keptSQL strips directives and substitutes false predicates for rewritten null tests.
//
// Takes info (*dialect.Info) which describes the dialect's comments and lexical rules.
// Takes query (*sqlmodel.AnalysedQuery) which supplies the SQL and its template.
//
// Returns string which holds the expected SQL for the conformance check.
func keptSQL(info *dialect.Info, query *sqlmodel.AnalysedQuery) string {
	lexicon := syntax.Lexicon{LinePrefix: info.Comments.LinePrefix, Rules: info.Lexical}
	kept := syntax.StripDirectives(query.SQL, lexicon, namespace.Default())
	var builder strings.Builder
	position := 0
	for segment := range nullTestSegments(query.Template.Segments) {
		found := strings.Index(kept[position:], segment.Text)
		if segment.Text == "" || found < 0 {
			continue
		}
		builder.WriteString(kept[position : position+found])
		builder.WriteString(emitkit.FalsePredicate)
		position += found + len(segment.Text)
	}
	builder.WriteString(kept[position:])
	return builder.String()
}

// nullTestSegments visits slice null tests in breadth-first order.
//
// Takes segments ([]sqlmodel.SQLSegment) which holds the template's root segments.
//
// Returns iter.Seq[*sqlmodel.SQLSegment] which yields pointers to the original segments.
func nullTestSegments(segments []sqlmodel.SQLSegment) iter.Seq[*sqlmodel.SQLSegment] {
	return func(yield func(*sqlmodel.SQLSegment) bool) {
		pending := [][]sqlmodel.SQLSegment{segments}
		for len(pending) > 0 {
			items := pending[0]
			pending = pending[1:]
			for index := range items {
				if items[index].Kind == sqlmodel.SegmentListNullTest && !yield(&items[index]) {
					return
				}
				if len(items[index].Children) > 0 {
					pending = append(pending, items[index].Children)
				}
			}
		}
	}
}

// renderTemplate renders a query's template in the executed form, with no condition,
// order or page a builder adds.
//
// Takes info (*dialect.Info) which describes the dialect.
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns emitkit.Rendered which holds the SQL and its driver arguments.
// Returns error when the template does not render.
func renderTemplate(info *dialect.Info, query *sqlmodel.AnalysedQuery) (emitkit.Rendered, error) {
	return emitkit.Render(query.Template, templateRenderer(info, query))
}

// templateRenderer returns the renderer of a query's templates in the executed form.
//
// Takes info (*dialect.Info) which describes the dialect.
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns *emitkit.Renderer which writes each slice's list as written for a form that
// binds by name, and expanded otherwise.
func templateRenderer(info *dialect.Info, query *sqlmodel.AnalysedQuery) *emitkit.Renderer {
	renderer := &emitkit.Renderer{
		NativeJSON:   false,
		WrapColumn:   nil,
		Query:        query,
		Quote:        info.Quoting(),
		Lists:        info.Lists,
		Form:         info.Placeholders.Execution,
		Placeholders: info.Placeholders,
		Omit:         0,
		ListMode:     emitkit.ListExpand,
		Prefix:       "",
		KeepStars:    true,
	}
	if info.Placeholders.BindsByName() {
		renderer.ListMode = emitkit.ListAsWritten
	}
	return renderer
}

// keepsWritten reports whether rendered tokens keep what a query wrote.
//
// A static query renders exactly what it wrote. A builder query may write more around it,
// such as the derived table it reads its rows from, so what it wrote need only appear in
// order. Whether that keeps its rows is the engine's to say, which RunEngineFacts asks.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
// Takes written ([]string) which holds the tokens the query wrote.
// Takes rendered ([]string) which holds the tokens its template rendered.
//
// Returns bool which is true when the rendered tokens keep the written ones.
func keepsWritten(query *sqlmodel.AnalysedQuery, written, rendered []string) bool {
	if !query.IsDynamic && !query.DynamicRuntime {
		return slices.Equal(written, rendered)
	}
	next := 0
	for _, token := range rendered {
		if next < len(written) && token == written[next] {
			next++
		}
	}
	return next == len(written)
}

// boundArguments counts executed arguments by placeholder identity.
//
// Anonymous occurrences bind separately. Named and numbered occurrences share a binding
// regardless of leading zeros or type annotation spelling.
//
// Takes forms (*dialect.Placeholders) which describes accepted and executed forms.
// Takes tokens ([]sqllex.Token) which are the SQL's significant tokens.
//
// Returns int which is the number of arguments.
func boundArguments(forms *dialect.Placeholders, tokens []sqllex.Token) int {
	distinct := make(map[string]bool)
	count := 0
	for _, token := range tokens {
		if token.Kind != sqllex.KindParameter {
			continue
		}
		count++
		distinct[placeholderIdentity(forms, token.Raw)] = true
	}
	if forms.Execution.Kind == dialect.PlaceholderAnonymous {
		return count
	}
	return len(distinct)
}

// placeholderIdentity names the binding one executed placeholder stands for.
//
// Takes forms (*dialect.Placeholders) which describes accepted and executed forms.
// Takes raw (string) which is the placeholder as written.
//
// Returns string which is the name, the number, or the raw text when the form does not
// read.
func placeholderIdentity(forms *dialect.Placeholders, raw string) string {
	reading, ok := forms.Read(raw)
	if !ok {
		return raw
	}
	switch forms.Execution.Kind {
	case dialect.PlaceholderNamed:
		return reading.Name
	case dialect.PlaceholderNumbered:
		return strconv.Itoa(reading.Number)
	case dialect.PlaceholderAnonymous:
	}
	return raw
}

// textTokens returns the text of the tokens that are not placeholders.
//
// Takes tokens ([]sqllex.Token) which are significant tokens.
//
// Returns []string which holds their text, in order.
func textTokens(tokens []sqllex.Token) []string {
	texts := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if token.Kind != sqllex.KindParameter {
			texts = append(texts, token.Raw)
		}
	}
	return texts
}
