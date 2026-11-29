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

package dialectkit

import (
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// ChangingRows returns an analyser that records the kind of row change its statement
// makes, so the analyser can judge a RETURNING clause against the dialect's
// Info.Returning.
//
// Takes change (ast.DataChange) which is the statement's kind.
// Takes analyse (func(P) (*ast.RawQueryAnalysis, error)) which analyses the statement
// with the dialect's parser.
//
// Returns func(P) (*ast.RawQueryAnalysis, error) which analyses the statement and records
// its kind on the analysis it returns.
func ChangingRows[P any](change ast.DataChange, analyse func(P) (*ast.RawQueryAnalysis, error)) func(P) (*ast.RawQueryAnalysis, error) {
	return func(parser P) (*ast.RawQueryAnalysis, error) {
		analysis, err := analyse(parser)
		if analysis != nil {
			analysis.DataChange = change
		}
		return analysis, err
	}
}

// KeepFirst returns the first count items with no spare capacity, so appending to the
// result never writes over the items after them, which another analysis may hold.
//
// Takes items ([]T) which are the items.
// Takes count (int) which is how many to keep, and it is held to the number of items.
//
// Returns []T which holds the kept items, or nil when count is not positive.
func KeepFirst[T any](items []T, count int) []T {
	if count <= 0 {
		return nil
	}
	return slices.Clip(items[:min(count, len(items))])
}

// IsStarColumn reports whether a projected column is a star, which stands for columns the
// catalogue knows only once it resolves the star, and so names them by the view's
// declared column list itself.
//
// Takes column (ast.RawOutputColumn) which is the projected column.
//
// Returns bool which is true for a star.
func IsStarColumn(column ast.RawOutputColumn) bool {
	return column.IsStar
}

// ColumnsFromNames builds name-only columns for a view's declared column list, each
// nullable and of unknown type, for when the view's query cannot be typed.
//
// Takes names ([]string) which are the declared column names.
//
// Returns []sqlmodel.Column which holds one column per name, or nil when there are no
// names.
func ColumnsFromNames(names []string) []sqlmodel.Column {
	if len(names) == 0 {
		return nil
	}
	columns := make([]sqlmodel.Column, len(names))
	for index, name := range names {
		columns[index] = sqlmodel.NewColumn(name, sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, ""), true)
	}
	return columns
}

// OverlayViewColumnNames renames a view query's projected columns by the view's declared
// column list, in order, keeping each column's expression and source so it is still
// typed.
//
// Every engine refuses a list longer than a projection with no star, and the undeclared
// argument says whether a shorter one is taken. A projection holding a star is left
// alone, as its width is not known until the catalogue expands the star, names its
// columns and compares the lengths.
//
// Takes analysis (*ast.RawQueryAnalysis) which receives the names in place, if non-nil.
// Takes names ([]string) which is the declared column list.
// Takes undeclared (ast.UndeclaredColumns) which says whether a shorter list is taken.
//
// Returns error when the list's length is one the engine refuses.
func OverlayViewColumnNames(analysis *ast.RawQueryAnalysis, names []string, undeclared ast.UndeclaredColumns) error {
	if analysis == nil || slices.ContainsFunc(analysis.OutputColumns, IsStarColumn) {
		return nil
	}
	projected := len(analysis.OutputColumns)
	if len(names) > projected {
		return fmt.Errorf("the view's column list has more names than its query has columns (%d names, %d columns); the engine refuses the surplus names", len(names), projected)
	}
	if undeclared == ast.UndeclaredColumnsRefused && len(names) < projected {
		return fmt.Errorf("the view's column list has fewer names than its query has columns (%d names, %d columns); the engine needs a name for every column", len(names), projected)
	}
	for columnIndex, name := range names {
		analysis.OutputColumns[columnIndex] = ast.RawOutputColumn{
			Name:       name,
			Expression: analysis.OutputColumns[columnIndex].Expression,
			TableAlias: analysis.OutputColumns[columnIndex].TableAlias,
			ColumnName: analysis.OutputColumns[columnIndex].ColumnName,
			IsStar:     false,
		}
	}
	return nil
}
