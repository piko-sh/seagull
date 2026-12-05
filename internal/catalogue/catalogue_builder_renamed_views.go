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
	"cmp"
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// relationName identifies a table or view a view's definition reads, by the key of the
// name of the schema holding it and the key of its own name.
type relationName struct {
	// schema is the key of the schema's name.
	schema string

	// name is the key of the relation's name.
	name string
}

// recordViewReads remembers the tables and views a view's definition reads, so a later
// rename of one of them reaches the view, and the functions it calls, so dropping an
// extension providing one reaches it too.
//
// Takes view (*sqlmodel.View) which is the view just created.
// Takes mutation (*ast.CreateView) which carries its definition and declared columns.
func (b *catalogueBuilder) recordViewReads(view *sqlmodel.View, mutation *ast.CreateView) {
	definition := mutation.Definition
	if definition == nil {
		return
	}

	reads, readsAny := b.relationsRead(definition)
	if b.info.ViewsFollowTheirTables {
		b.followingViews.add(view, mutation, reads, readsAny)
	}
	if b.viewReads == nil {
		b.viewReads = make(map[*sqlmodel.View]map[relationName]struct{})
	}
	b.viewReads[view] = reads
	if calls := collectFunctionCallsWithinLimit(definition).functions; len(calls) > 0 {
		if b.viewCalls == nil {
			b.viewCalls = make(map[*sqlmodel.View][]string)
		}
		b.viewCalls[view] = calls
	}
}

// relationOf returns how the views that read a relation in a schema record it.
//
// Takes schemaName (string) which is the name of the schema holding the relation.
// Takes name (string) which is the relation's name.
//
// Returns relationName which identifies the relation.
func (b *catalogueBuilder) relationOf(schemaName, name string) relationName {
	return relationName{schema: b.key(schemaName), name: b.key(name)}
}

// viewsReading lists the views the catalogue still holds that read a relation, ordered by
// schema and name so a refusal always names the same view.
//
// Takes relation (relationName) which identifies the relation.
//
// Returns []*sqlmodel.View which holds the views.
func (b *catalogueBuilder) viewsReading(relation relationName) []*sqlmodel.View {
	var views []*sqlmodel.View
	for view, reads := range b.viewReads {
		if !b.holdsView(view) {
			delete(b.viewReads, view)
			continue
		}
		if _, reads := reads[relation]; reads {
			views = append(views, view)
		}
	}
	slices.SortFunc(views, func(left, right *sqlmodel.View) int {
		return cmp.Or(cmp.Compare(left.Schema, right.Schema), cmp.Compare(left.Name, right.Name))
	})
	return views
}

// applyRenameToViews applies the engine's rule for the views that read a table being
// renamed. Depending on the engine, the views keep reading the table, the rename is
// refused, or the views break until a relation of the old name exists again.
//
// Takes schemaName (string) which is the name of the schema holding the table.
// Takes oldName (string) which is the table's name.
// Takes newName (string) which is the name it is given.
//
// Returns error when the engine refuses to rename a table a view reads.
func (b *catalogueBuilder) applyRenameToViews(schemaName, oldName, newName string) error {
	return b.applyRelationRenameToViews("table", schemaName, oldName, newName)
}

// applyRelationRenameToViews applies the engine's rule for the views that read a table or
// a view being renamed, as applyRenameToViews describes it.
//
// Takes kind (string) which names the kind of relation, table or view, for a message.
// Takes schemaName (string) which is the name of the schema holding the relation.
// Takes oldName (string) which is the relation's name.
// Takes newName (string) which is the name it is given.
//
// Returns error when the engine refuses to rename a relation a view reads.
func (b *catalogueBuilder) applyRelationRenameToViews(kind, schemaName, oldName, newName string) error {
	return b.carryViewReads(b.relationOf(schemaName, oldName), b.relationOf(schemaName, newName),
		func(view *sqlmodel.View) error {
			return fmt.Errorf("cannot rename %s %s because view %s reads it", kind, oldName, view.Name)
		},
		func(view *sqlmodel.View) string {
			return fmt.Sprintf("view %s reads %s, which a migration renamed to %s, and this engine resolves a view's tables by name",
				view.Name, oldName, newName)
		})
}

// applyMoveToViews applies the engine's rule for the views that read a table being moved
// to another schema, as it applies the rule for a rename.
//
// Takes sourceName (string) which is the name of the schema holding the table.
// Takes targetName (string) which is the name of the schema it moves to.
// Takes name (string) which is the table's name.
//
// Returns error when the engine refuses to move a table a view reads.
func (b *catalogueBuilder) applyMoveToViews(sourceName, targetName, name string) error {
	return b.applyRelationMoveToViews("table", sourceName, targetName, name)
}

// applyRelationMoveToViews applies the engine's rule for the views that read a table or a
// view being moved to another schema, as applyMoveToViews describes it.
//
// Takes kind (string) which names the kind of relation, table or view, for a message.
// Takes sourceName (string) which is the name of the schema holding the relation.
// Takes targetName (string) which is the name of the schema it moves to.
// Takes name (string) which is the relation's name.
//
// Returns error when the engine refuses to move a relation a view reads.
func (b *catalogueBuilder) applyRelationMoveToViews(kind, sourceName, targetName, name string) error {
	return b.carryViewReads(b.relationOf(sourceName, name), b.relationOf(targetName, name),
		func(view *sqlmodel.View) error {
			return fmt.Errorf("cannot move %s %s to schema %s because view %s reads it", kind, name, targetName, view.Name)
		},
		func(view *sqlmodel.View) string {
			return fmt.Sprintf("view %s reads %s, which a migration moved to schema %s, and this engine resolves a view's tables by name",
				view.Name, qualifiedName(sourceName, name), targetName)
		})
}

// carryViewReads applies the engine's rule on renames to the views that read a relation a
// migration renames or moves.
//
// Takes from (relationName) which is the relation before the change.
// Takes to (relationName) which is the relation after it.
// Takes refusal (func(*sqlmodel.View) error) which builds the error naming the first view
// when the engine refuses the change.
// Takes breakage (func(*sqlmodel.View) string) which says why a view breaks when the
// engine breaks it.
//
// Returns error when the engine refuses the change.
func (b *catalogueBuilder) carryViewReads(
	from, to relationName, refusal func(*sqlmodel.View) error, breakage func(*sqlmodel.View) string,
) error {
	views := b.viewsReading(from)
	switch b.info.ViewsOnRename {
	case dialect.ViewsRefuse:
		if len(views) > 0 {
			return refusal(views[0])
		}
	case dialect.ViewsBreak:
		for _, view := range views {
			b.breakView(view, breakage(view))
		}
	default:
		for _, view := range views {
			reads := b.viewReads[view]
			delete(reads, from)
			reads[to] = struct{}{}
		}
	}
	return nil
}

// forgetView removes dependency records when a definition leaves the catalogue.
//
// Takes view (*sqlmodel.View) which identifies the indexed view.
func (b *catalogueBuilder) forgetView(view *sqlmodel.View) {
	if view == nil {
		return
	}
	b.followingViews.remove(view)
	delete(b.brokenViews, view)
	delete(b.viewReads, view)
	delete(b.viewCalls, view)
}

// breakView records which definition needs to be checked when a relation returns.
//
// Takes view (*sqlmodel.View) which identifies the indexed view.
// Takes reason (string) which explains why the definition no longer resolves.
func (b *catalogueBuilder) breakView(view *sqlmodel.View, reason string) {
	view.Broken = reason
	if b.brokenViews == nil {
		b.brokenViews = make(map[*sqlmodel.View]struct{})
	}
	b.brokenViews[view] = struct{}{}
}

// restoreBrokenViews mends each broken view once the catalogue again holds every relation
// its definition reads. An engine whose views name their tables resolves them as soon as
// a relation of the old name exists.
func (b *catalogueBuilder) restoreBrokenViews() {
	for view := range b.brokenViews {
		if b.holdsEveryRelation(b.viewReads[view]) {
			view.Broken = ""
			delete(b.brokenViews, view)
		}
	}
}

// holdsEveryRelation reports whether the catalogue holds every relation.
//
// Takes relations (map[relationName]struct{}) which are the relations.
//
// Returns bool which is true when none is missing.
func (b *catalogueBuilder) holdsEveryRelation(relations map[relationName]struct{}) bool {
	for relation := range relations {
		if !b.holdsRelation(relation) {
			return false
		}
	}
	return true
}

// holdsRelation reports whether the catalogue holds a table or a view in a relation's
// schema under its name.
//
// Takes relation (relationName) which identifies the relation.
//
// Returns bool which is true when such a relation exists.
func (b *catalogueBuilder) holdsRelation(relation relationName) bool {
	schema := b.catalogue.Schemas[relation.schema]
	return schema != nil && schemaHoldsTableOrView(schema, relation.name)
}

// applyDropToViews handles views that read a table being dropped.
//
// An engine that protects views refuses the drop unless CASCADE is given, which drops the
// views too. Otherwise the views break until a relation of the name exists again.
//
// Takes mutation (*ast.DroppedRelation) which is the DROP TABLE.
// Takes schemaName (string) which is the name of the schema holding the table.
//
// Returns error when the engine refuses to drop a table a view reads.
func (b *catalogueBuilder) applyDropToViews(mutation *ast.DroppedRelation, schemaName string) error {
	return b.applyRelationDropToViews("table", mutation, schemaName)
}

// applyRelationDropToViews handles views that read a table or a view being dropped, as
// applyDropToViews describes it.
//
// Takes kind (string) which names the kind of relation, table or view, for a message.
// Takes mutation (*ast.DroppedRelation) which is the DROP.
// Takes schemaName (string) which is the name of the schema holding the relation.
//
// Returns error when the engine refuses to drop a relation a view reads.
func (b *catalogueBuilder) applyRelationDropToViews(kind string, mutation *ast.DroppedRelation, schemaName string) error {
	views := b.viewsReading(b.relationOf(schemaName, mutation.Relation.Name))
	if len(views) == 0 {
		return nil
	}
	if b.info.ViewsOnDrop != dialect.ViewsRefuse {
		for _, view := range views {
			b.breakView(view, fmt.Sprintf("view %s reads %s, which a migration dropped", view.Name, mutation.Relation.Name))
		}
		return nil
	}
	if !mutation.Cascade {
		return fmt.Errorf("cannot drop %s %s because view %s reads it. Drop the view first or write CASCADE",
			kind, mutation.Relation.Name, views[0].Name)
	}
	b.dropViewsCascading(views)
	return nil
}

// dropViewsCascading drops views and, in turn, every view that reads one of them, as a
// DROP ... CASCADE does.
//
// Takes views ([]*sqlmodel.View) which are the views to drop.
func (b *catalogueBuilder) dropViewsCascading(views []*sqlmodel.View) {
	for len(views) > 0 {
		view := views[0]
		views = views[1:]
		if !b.holdsView(view) {
			continue
		}
		relation := b.relationOf(view.Schema, view.Name)
		delete(b.catalogue.Schemas[relation.schema].Views, relation.name)
		b.forgetView(view)
		views = append(views, b.viewsReading(relation)...)
	}
}
