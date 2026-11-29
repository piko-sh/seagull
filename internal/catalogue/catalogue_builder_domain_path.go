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

package catalogue

import (
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// domainCommentScope identifies explicitly declared domains and a literal search path
// whose database and role have stayed attributable to the current session.
type domainCommentScope struct {
	// declared holds the domains created by CREATE DOMAIN in the current session.
	declared map[*sqlmodel.Domain]struct{}

	// firstTypeSchemaExplicit is true when the last SET search_path named its first type
	// schema explicitly.
	firstTypeSchemaExplicit bool

	// opaqueStatement is true when a statement with unknown session effects has run since
	// the migration began.
	opaqueStatement bool
}

// declare records domain as explicitly declared in the current session.
//
// Takes domain (*sqlmodel.Domain) which is the declared domain.
func (scope *domainCommentScope) declare(domain *sqlmodel.Domain) {
	if scope.declared == nil {
		scope.declared = make(map[*sqlmodel.Domain]struct{})
	}
	scope.declared[domain] = struct{}{}
}

// observe keeps declarations across statements with known session effects. A fresh path
// cannot identify the database of a declaration preceding a database switch.
//
// Takes change (*ast.SchemaChange) which is the statement just applied, or nil when it
// was not a schema change.
func (scope *domainCommentScope) observe(change *ast.SchemaChange) {
	if change != nil {
		switch operation := change.Op.(type) {
		case *ast.SetSearchPath:
			scope.firstTypeSchemaExplicit = operation.FirstTypeSchemaExplicit
			return
		case *ast.CreateSchema, *ast.CreateDomain, *ast.CreateEnum, *ast.Comment:
			return
		}
	}
	clear(scope.declared)
	scope.firstTypeSchemaExplicit = false
	scope.opaqueStatement = true
}

// endMigration expires assertions that could have used a transaction-local role or
// database. A later declaration can establish ownership on the following transaction.
//
// Takes localPath (bool) which is true when the migration set a transaction-local search
// path.
func (scope *domainCommentScope) endMigration(localPath bool) {
	if scope.opaqueStatement {
		clear(scope.declared)
		scope.opaqueStatement = false
	}
	if localPath {
		scope.firstTypeSchemaExplicit = false
	}
}

// firstTypeCommentDomain reports whether the first visible type must be the domain
// declared in this session. An earlier ordinary schema can hold an external type even
// when replay has seen CREATE SCHEMA for it.
//
// Takes schema (*sqlmodel.Schema) which holds the domain.
// Takes domain (*sqlmodel.Domain) which is the domain the comment names.
//
// Returns bool which is true when the domain was declared in this session and its schema
// is first on an explicit search path.
func (b *catalogueBuilder) firstTypeCommentDomain(schema *sqlmodel.Schema, domain *sqlmodel.Domain) bool {
	if _, known := b.domainComments.declared[domain]; !known || !b.domainComments.firstTypeSchemaExplicit {
		return false
	}
	path := b.catalogue.SearchPath
	return len(path) > 0 && b.sameName(path[0], schema.Name)
}
