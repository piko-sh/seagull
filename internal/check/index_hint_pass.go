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
	"context"
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// primaryIndexName is the name MySQL and MariaDB give a table's primary key index.
	primaryIndexName = "primary"

	// automaticIndexPrefix starts the name SQLite gives the index of a UNIQUE or PRIMARY KEY
	// constraint, as in sqlite_autoindex_users_1, which no migration names.
	automaticIndexPrefix = "sqlite_autoindex_"
)

// indexHintPass warns about an index hint naming an index the table it follows does not
// have, which MySQL, MariaDB and SQLite refuse when the query runs.
type indexHintPass struct {
	// catalogue holds the tables, their indexes and the views.
	catalogue *sqlmodel.Catalogue
}

// Analyse checks each index hint the dialect recorded for the query.
//
// Takes subject (*DiagnosticContext) which holds the query and its analysis.
//
// Returns []diag.SourceError which holds a warning per index the engine would not find.
func (p *indexHintPass) Analyse(_ context.Context, subject *DiagnosticContext) []diag.SourceError {
	if subject.RawAnalysis == nil || p.catalogue == nil {
		return nil
	}
	hinter, hints := subject.RawAnalysis.Detail.(ast.IndexHinter)
	if !hints {
		return nil
	}
	line := 0
	if subject.Query != nil {
		line = subject.Query.Line
	}
	var diagnostics []diag.SourceError
	for _, hint := range hinter.IndexHints() {
		for _, message := range p.hintProblems(subject.RawAnalysis, hint) {
			diagnostics = append(diagnostics, diagbuild.Block(subject.Filename, line, diag.CodeIndexHintWithoutIndex,
				diag.SeverityWarning, message))
		}
	}
	return diagnostics
}

// hintProblems finds the names of a hint the engine would find no index for.
//
// Every name counts when the hint follows a view, or a common table expression on an
// engine that refuses a hint there, and otherwise each name the table has no index of. A
// hint following a virtual table or a relation the catalogue does not hold is left to the
// engine.
//
// Takes query (*ast.RawQueryAnalysis) which is the statement the hint is in.
// Takes hint (ast.IndexHint) which is the hint.
//
// Returns []string which holds a message per name the engine would not find.
func (p *indexHintPass) hintProblems(query *ast.RawQueryAnalysis, hint ast.IndexHint) []string {
	if len(hint.Names) == 0 {
		return nil
	}
	if namesCTE(query, hint.Table.Name) || namesCTE(hint.Query, hint.Table.Name) {
		if !hint.CommonTablesRefused {
			return nil
		}
		return []string{fmt.Sprintf("%s (%s) follows common table expression %q, which has no indexes, so the engine "+
			"refuses the query", hint.Clause, strings.Join(hint.Names, ", "), hint.Table.Name)}
	}
	table := p.catalogue.LookupTable(hint.Table.Schema, hint.Table.Name)
	if table == nil {
		if hint.ViewsIgnored || p.catalogue.LookupView(hint.Table.Schema, hint.Table.Name) == nil {
			return nil
		}
		return []string{fmt.Sprintf("%s (%s) follows view %q, which has no indexes, so the engine refuses the query",
			hint.Clause, strings.Join(hint.Names, ", "), hint.Table.Name)}
	}
	if table.IsVirtual {
		return nil
	}
	var messages []string
	for _, name := range hint.Names {
		if !hasIndexNamed(table, name) {
			messages = append(messages, fmt.Sprintf("%s names index %q, which table %q does not have, so the engine refuses "+
				"the query", hint.Clause, name, table.Name))
		}
	}
	return messages
}

// namesCTE reports whether a query defines a common table expression of a name, which a
// hint following that name reads in place of any table.
//
// Takes query (*ast.RawQueryAnalysis) which is the query, or nil.
// Takes name (string) which is the name.
//
// Returns bool which is true when the query defines such an expression.
func namesCTE(query *ast.RawQueryAnalysis, name string) bool {
	if query == nil {
		return false
	}
	for index := range query.CTEDefinitions {
		if strings.EqualFold(query.CTEDefinitions[index].Name, name) {
			return true
		}
	}
	return false
}

// hasIndexNamed reports whether a table has an index of a name, without regard to case.
//
// The index may be one the migrations create, the index of a UNIQUE or PRIMARY KEY
// constraint under the constraint's name, the primary key's index PRIMARY, or the index
// SQLite creates for a constraint, whose name starts sqlite_autoindex_ and the table's.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes name (string) which is the index name the hint gives.
//
// Returns bool which is true when the table has the index.
func hasIndexNamed(table *sqlmodel.Table, name string) bool {
	lowered := strings.ToLower(name)
	if lowered == primaryIndexName || strings.HasPrefix(lowered, automaticIndexPrefix+strings.ToLower(table.Name)+"_") {
		return true
	}
	for index := range table.Indexes {
		if strings.EqualFold(table.Indexes[index].Name, name) {
			return true
		}
	}
	for index := range table.Constraints {
		constraint := &table.Constraints[index]
		if (constraint.Kind == sqlmodel.ConstraintUnique || constraint.Kind == sqlmodel.ConstraintPrimaryKey) &&
			strings.EqualFold(constraint.Name, name) {
			return true
		}
	}
	return false
}
