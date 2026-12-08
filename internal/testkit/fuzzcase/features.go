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

package fuzzcase

import (
	"slices"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

// familyFeaturePrefix identifies fixed query families in audit reports.
const familyFeaturePrefix = "family/"

// expressionFeaturePrefix identifies grammar expression operations in audit reports.
const expressionFeaturePrefix = "expression/"

// compositionFeaturePrefix identifies grammar relations and modifiers in audit reports.
const compositionFeaturePrefix = "composition/"

// engineCapabilities records explicitly admitted engine extensions.
type engineCapabilities struct {
	// writes enables UPDATE and DELETE in the model.
	writes bool

	// expansion enables projection expressions that return several rows.
	expansion bool

	// qualify enables filtering after window evaluation.
	qualify bool

	// locking enables row locks after pagination.
	locking bool

	// settings enables a trailing settings clause.
	settings bool
}

// capabilities is the fixed engine capability table for structured inputs.
var capabilities = map[string]engineCapabilities{
	engineprofile.Postgres:    {locking: true, writes: true, expansion: true, qualify: false, settings: false},
	engineprofile.SQLite:      {locking: false, writes: true, expansion: false, qualify: false, settings: false},
	engineprofile.MySQL:       {locking: true, writes: true, expansion: false, qualify: false, settings: false},
	engineprofile.MariaDB:     {locking: true, writes: true, expansion: false, qualify: false, settings: false},
	engineprofile.DuckDB:      {locking: false, writes: true, expansion: true, qualify: true, settings: false},
	engineprofile.ClickHouse:  {locking: false, writes: false, expansion: true, qualify: true, settings: true},
	engineprofile.CockroachDB: {locking: true, writes: true, expansion: false, qualify: false, settings: false},
	engineprofile.TimescaleDB: {locking: true, writes: true, expansion: true, qualify: false, settings: false},
}

// shapeFeatures names the query families over the two integer tables in shape order.
var shapeFeatures = [...]string{
	"select", "boolean", "distinct", "grouping", "aggregate", "left-join", "inner-join", "window", "compound", "cte",
	"correlated", "in-list", "case", "star", "insert", "update", "delete", "having", "derived", "set-returning",
	"qualify", "settings", "coalesce", "not-in-list",
}

// grammarSources names the grammar's relation operations, indexed by shape.
var grammarSources = [grammarSourceCount]string{sourceTable: "table", sourceLeftJoin: "left-join", sourceInnerJoin: "inner-join",
	sourceCTE: "cte", sourceDerived: "derived"}

// grammarModifiers names the grammar's row-shaping flags.
var grammarModifiers = []struct {
	// feature names the modifier in audit reports.
	feature string
	// flag is the bit that enables the modifier.
	flag byte
}{
	{flag: 1, feature: "pagination"}, {flag: grammarDistinct, feature: "distinct"},
	{flag: grammarGrouped, feature: "grouping"}, {flag: grammarWindow, feature: "window"},
}

// expressionFeatures names every enabled composable expression operation.
var expressionFeatures = []string{
	"column", "literal", "parameter", "+", "-", "coalesce", "case", "negate", "true",
	"=", "<>", ">", ">=", "<", "<=", "AND", "OR", "NOT", "IS NULL", "IS NOT NULL", "IN", "NOT IN",
}

// Features records operations present in the independently decoded model.
//
// Returns []string which names the features exercised by this input.
func (m Model) Features() []string {
	if m.at(0) == Version {
		switch {
		case m.Shape >= statementShapeStart:
			return []string{familyFeaturePrefix + statementFeatures[m.Shape-statementShapeStart]}
		case m.Shape >= valueShapeStart:
			return []string{familyFeaturePrefix + valueFeatures[m.Shape-valueShapeStart]}
		case m.Shape >= extendedShapeStart:
			return []string{familyFeaturePrefix + extendedFeatures[m.Shape-extendedShapeStart]}
		default:
			return []string{familyFeaturePrefix + shapeFeatures[m.Shape]}
		}
	}
	features := []string{compositionFeaturePrefix + grammarSources[m.Shape]}
	for _, modifier := range grammarModifiers {
		if m.modifierApplies(modifier.flag) {
			features = append(features, compositionFeaturePrefix+modifier.feature)
		}
	}
	projections, predicate := m.grammarExpressions()
	for _, node := range append(projections, predicate) {
		features = appendExpressionFeatures(features, node)
	}
	slices.Sort(features)
	return slices.Compact(features)
}

// modifierApplies reports whether a row-shaping flag takes effect in the query.
//
// Takes flag (byte) which is one modifier bit.
//
// Returns bool which is false for a window that grouping replaces.
func (m Model) modifierApplies(flag byte) bool {
	if m.Flags&flag == 0 {
		return false
	}
	return flag != grammarWindow || m.Flags&grammarGrouped == 0
}

// RequiredFeatures lists the independent coverage obligations for an engine.
//
// Takes engine (string) which selects the capability table entry.
//
// Returns []string which names all required positive seed features.
func RequiredFeatures(engine string) []string {
	if _, ok := capabilities[engine]; !ok {
		return nil
	}
	var features []string
	for shape, feature := range shapeFeatures {
		if supportsShape(engine, shape) {
			features = append(features, familyFeaturePrefix+feature)
		}
	}
	features = appendFamilyFeatures(features, engine, extendedShapeStart, extendedFeatures[:])
	features = appendFamilyFeatures(features, engine, valueShapeStart, valueFeatures[:])
	features = appendFamilyFeatures(features, engine, statementShapeStart, statementFeatures[:])
	for _, feature := range expressionFeatures {
		features = append(features, expressionFeaturePrefix+feature)
	}
	for _, feature := range grammarSources {
		features = append(features, compositionFeaturePrefix+feature)
	}
	for _, modifier := range grammarModifiers {
		features = append(features, compositionFeaturePrefix+modifier.feature)
	}
	slices.Sort(features)
	return features
}

// appendFamilyFeatures records the supported families of one block of shapes.
//
// Takes features ([]string) which accumulates coverage obligations.
// Takes engine (string) which selects the supported shapes.
// Takes start (int) which is the block's first shape.
// Takes names ([]string) which names the block's shapes in order.
//
// Returns []string which includes each supported family.
func appendFamilyFeatures(features []string, engine string, start int, names []string) []string {
	for index, feature := range names {
		if supportsShape(engine, start+index) {
			features = append(features, familyFeaturePrefix+feature)
		}
	}
	return features
}

// appendExpressionFeatures records every operation in an expression tree.
//
// Takes features ([]string) which accumulates coverage.
// Takes node (expression) which owns typed children.
//
// Returns []string which includes the node and its descendants.
func appendExpressionFeatures(features []string, node expression) []string {
	features = append(features, expressionFeaturePrefix+node.operation)
	for _, child := range node.children {
		features = appendExpressionFeatures(features, child)
	}
	return features
}
