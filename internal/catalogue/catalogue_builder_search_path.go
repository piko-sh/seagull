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
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// opaqueSearchPath marks an operation that could replace the whole path, including
// whether the system catalogue is implicit or has an explicit position.
const opaqueSearchPath = -1

// searchPaths tracks the search path the migrations replay with, which SET search_path
// changes as the database's session setting does.
//
// The migrations run on one session, so a SET lasts for the rest of the migrations and a
// SET LOCAL until the end of the migration that makes it. Queries run on other sessions,
// whose search path is the one the migrations started with, so the catalogue keeps that
// one once each migration is replayed.
type searchPaths struct {
	// start is the search path the migrations start with, the dialect's own.
	start []string

	// session is the search path the migrations have set, or the start one.
	session []string

	// local is the search path a SET LOCAL gave the current migration, when localSet.
	local []string

	// sessionUnknown locates the first session-dependent schema of the session path. Zero
	// denotes a fully literal path.
	sessionUnknown int

	// localUnknown locates the first session-dependent schema of the SET LOCAL path. Zero
	// denotes a fully literal path.
	localUnknown int

	// unresolved marks a session whose active catalogue may have changed. Even two-part
	// schema.object names are relative to that catalogue until the setting is reset.
	unresolved bool

	// localSet is true while a SET LOCAL holds for the current migration.
	localSet bool
}

// newSearchPaths returns the search paths of migrations that start with a search path.
//
// Takes start ([]string) which is the dialect's search path.
//
// Returns searchPaths which holds the start path as the session's.
func newSearchPaths(start []string) searchPaths {
	return searchPaths{start: slices.Clone(start), session: slices.Clone(start), local: nil, localSet: false, unresolved: false, sessionUnknown: 0, localUnknown: 0}
}

// current returns the search path a statement of the current migration replays with.
//
// Returns []string which is the SET LOCAL path while one holds, or the session's.
func (paths *searchPaths) current() []string {
	if paths.localSet {
		return paths.local
	}
	return paths.session
}

// beginMigration gives the catalogue the search path the migrations' session holds as a
// migration starts.
func (b *catalogueBuilder) beginMigration() {
	b.useSearchPath(b.searchPaths.current())
}

// endMigration ends what a SET LOCAL set, as the migration's transaction ends, and gives
// the catalogue back the search path the migrations started with, for the queries.
func (b *catalogueBuilder) endMigration() {
	b.domainComments.endMigration(b.searchPaths.localSet)
	b.searchPaths.local, b.searchPaths.localSet = nil, false
	b.useSearchPath(b.searchPaths.start)
}

// applySearchPath admits a literal path using the dialect's schema selection rules. When
// a name could refer to an attached catalogue outside the schema source, skip subsequent
// mutations until RESET restores the original catalogue.
//
// Takes operation (*ast.SetSearchPath) which is the parsed SET search_path statement.
func (b *catalogueBuilder) applySearchPath(operation *ast.SetSearchPath) {
	if operation.RequireSchemas {
		if len(operation.Schemas) == 0 {
			b.searchPaths.unresolved = true
			return
		}
		for _, name := range operation.Schemas {
			if b.catalogue.Schemas[b.key(name)] == nil {
				b.searchPaths.unresolved = true
				message := fmt.Sprintf("search path entry %q is absent from the supplied schema and may name an attached catalogue. "+
					"Migration changes are skipped until RESET or DEFAULT restores the path", name)
				b.statementDiagnostics = append(b.statementDiagnostics, diagbuild.Block(b.statement.filename, max(b.statement.line, 1),
					diag.CodePartlyAnalysed, diag.SeverityWarning, message))
				return
			}
		}
	}
	b.setSearchPath(operation.Schemas, operation.Local, operation.FirstUnresolved)
}

// setSearchPath records a search path for the migration alone or for the session, and
// gives it to the catalogue. A path set for the session ends any SET LOCAL.
//
// Takes path ([]string) which is the search path.
// Takes local (bool) which is true for a path that lasts for the migration alone.
// Takes firstUnresolved (int) which is the first unknown position, or zero.
func (b *catalogueBuilder) setSearchPath(path []string, local bool, firstUnresolved int) {
	if local {
		b.searchPaths.local, b.searchPaths.localSet = slices.Clone(path), true
		b.searchPaths.localUnknown = firstUnresolved
	} else {
		b.searchPaths.session = slices.Clone(path)
		b.searchPaths.sessionUnknown = firstUnresolved
		b.searchPaths.local, b.searchPaths.localSet = nil, false
	}
	b.useSearchPath(b.searchPaths.current())
}

// firstUnresolved gives the one-based position of the first session-dependent name. A
// literal SET can restore the session path after an opaque statement.
//
// Returns int which is the position, 1 for an opaque path, or zero for a literal one.
func (paths *searchPaths) firstUnresolved() int {
	first := paths.unknownPosition()
	if first == opaqueSearchPath {
		return 1
	}
	return first
}

// unknownPosition distinguishes an opaque path replacement from a role-dependent entry.
//
// Returns int which is opaqueSearchPath for an opaque replacement, the one-based position
// of the first session-dependent entry, or zero for a literal path.
func (paths *searchPaths) unknownPosition() int {
	if paths.localSet {
		return paths.localUnknown
	}
	return paths.sessionUnknown
}

// beforeCatalogArray returns the literal schemas preceding a known system array and
// reports whether a session-dependent entry might resolve its name before the system.
//
// Takes path ([]string) which is the current search path.
// Takes systemPosition (int) which is the zero-based position of the system schema.
//
// Returns []string which is the literal prefix of path, or nil for an opaque path.
// Returns bool which is true when an unknown entry may precede the system schema.
func (paths *searchPaths) beforeCatalogArray(path []string, systemPosition int) ([]string, bool) {
	first := paths.unknownPosition()
	if first == opaqueSearchPath {
		return nil, true
	}
	if first > 0 && first <= systemPosition+1 {
		return path[:first-1], true
	}
	return path, false
}

// rowTypePathKnown reports whether the path to a selected relation-owned type contains
// only represented schemas whose positions the migration established.
//
// Takes selected (string) which is the schema holding the relation-owned type.
//
// Returns bool which is true when every schema up to selected is known and modelled.
func (b *catalogueBuilder) rowTypePathKnown(selected string) bool {
	unknown := b.searchPaths.firstUnresolved()
	selectedKey := b.key(selected)
	if len(b.catalogue.SearchPath) == 0 {
		return unknown == 0 && b.key(b.catalogue.DefaultSchema) == selectedKey
	}
	for i, entry := range b.catalogue.SearchPath {
		key := b.key(entry)
		if (unknown > 0 && i+1 >= unknown) || b.catalogue.Schemas[key] == nil {
			return false
		}
		if key == selectedKey {
			return true
		}
	}
	return false
}

// useSearchPath gives the catalogue a search path, its first schema the default one.
//
// Takes path ([]string) which is the search path.
func (b *catalogueBuilder) useSearchPath(path []string) {
	b.catalogue.SearchPath = slices.Clone(path)
	b.catalogue.DefaultSchema = ""
	if len(path) > 0 {
		b.catalogue.DefaultSchema = path[0]
	}
}

// creationSchema returns the name of the schema an unqualified object is created in, as
// the database chooses it. That is the first schema on the search path that exists, or
// the first on the path when none exists yet, since a schema made outside the migrations
// may hold it.
//
// Returns string which is the schema's canonical name.
func (b *catalogueBuilder) creationSchema() string {
	for _, name := range b.catalogue.SearchPath {
		if b.catalogue.Schemas[b.key(name)] != nil {
			return name
		}
	}
	return b.catalogue.DefaultSchema
}

// schemaHolding returns the schema an existing object a statement names is in, either the
// named schema or, for an unqualified name, the first schema on the search path that
// holds it, as the database looks it up. It never creates a schema.
//
// Takes schemaName (string) which is the name's schema qualifier, or empty.
// Takes holds (func(*sqlmodel.Schema) bool) which reports whether a schema holds the
// object.
//
// Returns *sqlmodel.Schema which is the schema holding the object, or nil when none does.
func (b *catalogueBuilder) schemaHolding(schemaName string, holds func(*sqlmodel.Schema) bool) *sqlmodel.Schema {
	for _, schemaKey := range b.catalogue.SchemaNamesFor(schemaName) {
		if schema := b.catalogue.Schemas[schemaKey]; schema != nil && holds(schema) {
			return schema
		}
	}
	return nil
}
