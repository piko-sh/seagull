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

package check

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/internal/testkit/fakedialect"
)

type indexHintDetail struct {
	hints []ast.IndexHint
}

func (indexHintDetail) EngineDetail() {}

func (d indexHintDetail) IndexHints() []ast.IndexHint { return d.hints }

func indexHintCatalogue() *sqlmodel.Catalogue {
	catalogue := fakedialect.NewCatalogue("main")
	catalogue.Schemas["main"].Tables["posts"] = &sqlmodel.Table{
		Name:        "posts",
		Columns:     []sqlmodel.Column{{Name: "id"}, {Name: "slug"}, {Name: "author"}},
		Indexes:     []sqlmodel.Index{{Name: "posts_by_author", Columns: []string{"author"}}},
		Constraints: []sqlmodel.Constraint{{Name: "posts_slug_key", Kind: sqlmodel.ConstraintUnique, Columns: []string{"slug"}}},
	}
	catalogue.Schemas["main"].Tables["documents"] = &sqlmodel.Table{Name: "documents", IsVirtual: true}
	catalogue.Schemas["main"].Views["recent_posts"] = &sqlmodel.View{Name: "recent_posts"}
	return catalogue
}

func TestIndexHintPass(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		table     string
		names     []string
		cte       bool
		refuseCTE bool
		viewsOK   bool
		wantCount int
	}{
		{name: "an index the migrations create is found in other case", table: "posts", names: []string{"POSTS_BY_AUTHOR"}},
		{name: "a unique constraint's index is found by its name", table: "posts", names: []string{"posts_slug_key"}},
		{name: "the primary key index is found", table: "posts", names: []string{"PRIMARY"}},
		{name: "an index SQLite creates for a constraint is found", table: "posts", names: []string{"sqlite_autoindex_posts_1"}},
		{name: "each missing name is reported", table: "posts", names: []string{"posts_by_author", "absent", "gone"}, wantCount: 2},
		{name: "a view has no indexes", table: "recent_posts", names: []string{"posts_by_author"}, wantCount: 1},
		{name: "a view an engine ignores the hint on is left alone", table: "recent_posts", names: []string{"posts_by_author"},
			viewsOK: true},
		{name: "a virtual table is left to the engine", table: "documents", names: []string{"absent"}},
		{name: "a relation the catalogue lacks is left to the engine", table: "elsewhere", names: []string{"absent"}},
		{name: "a hint without names names nothing", table: "posts", names: nil},
		{name: "a common table expression an engine ignores the hint on is left alone", table: "posts", names: []string{"absent"},
			cte: true},
		{name: "a common table expression an engine refuses the hint on has no indexes", table: "posts", names: []string{"absent"},
			cte: true, refuseCTE: true, wantCount: 1},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			analysis := &ast.RawQueryAnalysis{}
			if testCase.cte {
				analysis.CTEDefinitions = []ast.RawCTEDefinition{{Name: testCase.table}}
			}
			analysis.Detail = indexHintDetail{hints: []ast.IndexHint{{
				Query: analysis, Clause: "USE INDEX", Names: testCase.names, Table: ast.TableReference{Name: testCase.table},
				CommonTablesRefused: testCase.refuseCTE, ViewsIgnored: testCase.viewsOK,
			}}}
			subject := &DiagnosticContext{Query: &sqlmodel.AnalysedQuery{Name: "Hinted", Line: 4}, RawAnalysis: analysis,
				Filename: "hinted.sql"}

			diagnostics := (&indexHintPass{catalogue: indexHintCatalogue()}).Analyse(t.Context(), subject)

			require.Len(t, diagnostics, testCase.wantCount)
			for _, diagnostic := range diagnostics {
				assert.Equal(t, diag.CodeIndexHintWithoutIndex, diagnostic.Code)
				assert.Equal(t, diag.SeverityWarning, diagnostic.Severity)
				assert.Equal(t, 4, diagnostic.Line)
			}
		})
	}
}

func TestIndexHintPassSkipsWhatItCannotCheck(t *testing.T) {
	t.Parallel()

	catalogue := indexHintCatalogue()
	hinted := &ast.RawQueryAnalysis{Detail: indexHintDetail{hints: []ast.IndexHint{{
		Clause: "USE INDEX", Names: []string{"absent"}, Table: ast.TableReference{Name: "posts"},
	}}}}

	assert.Empty(t, (&indexHintPass{catalogue: nil}).Analyse(t.Context(), &DiagnosticContext{RawAnalysis: hinted}), "no catalogue")
	assert.Empty(t, (&indexHintPass{catalogue: catalogue}).Analyse(t.Context(), &DiagnosticContext{}), "no analysis")
	assert.Empty(t, (&indexHintPass{catalogue: catalogue}).Analyse(t.Context(),
		&DiagnosticContext{RawAnalysis: &ast.RawQueryAnalysis{}}), "a dialect that records no hints")
}
