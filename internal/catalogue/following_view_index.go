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
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// followingViewIndex identifies the views to revisit when the columns of a relation
// change.
type followingViewIndex struct {
	// byView maps each view to its current dependency record.
	byView map[*sqlmodel.View]*followingView

	// byName indexes views by the relation names they read.
	byName map[string]map[*followingView]struct{}

	// any holds definitions too deeply nested to identify every relation read.
	any map[*followingView]struct{}

	// next assigns creation order to new definitions.
	next int
}

// add indexes each relation name read by the definition. A view can read the same name in
// more than one schema, so its per-name entry is shared.
//
// Takes view (*sqlmodel.View) which identifies the indexed view.
// Takes mutation (*ast.CreateView) which contains the view definition.
// Takes relations (map[relationName]struct{}) which lists the relations read by the view.
// Takes readsAny (bool) which reports whether some dependencies could not be identified.
func (index *followingViewIndex) add(view *sqlmodel.View, mutation *ast.CreateView, relations map[relationName]struct{}, readsAny bool) {
	if index.byView == nil {
		index.byView = make(map[*sqlmodel.View]*followingView)
		index.byName = make(map[string]map[*followingView]struct{})
	}
	following := &followingView{
		order:      index.next,
		view:       view,
		definition: mutation.Definition,
		declared:   slices.Clone(mutation.Columns),
		reads:      make(map[string]struct{}, len(relations)),
		readsAny:   readsAny,
	}
	index.next++
	index.byView[view] = following
	for relation := range relations {
		following.reads[relation.name] = struct{}{}
		if index.byName[relation.name] == nil {
			index.byName[relation.name] = make(map[*followingView]struct{})
		}
		index.byName[relation.name][following] = struct{}{}
	}
	if readsAny {
		if index.any == nil {
			index.any = make(map[*followingView]struct{})
		}
		index.any[following] = struct{}{}
	}
}

// remove forgets a dropped or replaced definition.
//
// Takes view (*sqlmodel.View) which identifies the indexed view.
func (index *followingViewIndex) remove(view *sqlmodel.View) {
	following := index.byView[view]
	if following == nil {
		return
	}
	for name := range following.reads {
		readers := index.byName[name]
		delete(readers, following)
		if len(readers) == 0 {
			delete(index.byName, name)
		}
	}
	delete(index.any, following)
	delete(index.byView, view)
}

// affected follows the changed names through their readers. Derivation visits this set in
// creation order and propagates a change only when a view's columns change.
//
// Takes changed (map[string]struct{}) which contains the folded names of changed
// relations.
// Takes key (func(string) string) which folds a view name for lookup in the index.
//
// Returns []*followingView which lists dependent views once each in creation order.
func (index *followingViewIndex) affected(changed map[string]struct{}, key func(string) string) []*followingView {
	if len(changed) == 0 {
		return nil
	}
	var views []*followingView
	seen := make(map[*followingView]struct{})
	collect := func(readers map[*followingView]struct{}) {
		for view := range readers {
			if _, exists := seen[view]; exists {
				continue
			}
			seen[view] = struct{}{}
			views = append(views, view)
		}
	}
	collect(index.any)
	for name := range changed {
		collect(index.byName[name])
	}
	for i := 0; i < len(views); i++ {
		collect(index.byName[key(views[i].view.Name)])
	}
	slices.SortFunc(views, func(left, right *followingView) int { return cmp.Compare(left.order, right.order) })
	return views
}
