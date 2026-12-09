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

package dialect_ast

import (
	"seagull.sh/seagull/internal/dialect/ast"
)

const (
	// JoinSideLeft is the left side of a join, holding the rows of the tables the join
	// follows.
	JoinSideLeft = ast.JoinSideLeft

	// JoinSideRight is the right side of a join, holding the rows of the table it joins.
	JoinSideRight = ast.JoinSideRight
)

var (
	// JoinInner is an inner join, where a row of either side without a match is dropped, and
	// neither side's columns become nullable.
	JoinInner = ast.JoinInner

	// JoinLeft is a left outer join, where every left row is kept, and the right side's
	// columns are NULL where it has no match.
	JoinLeft = ast.JoinLeft

	// JoinRight is a right outer join, where every right row is kept, and the left side's
	// columns are NULL where it has no match.
	JoinRight = ast.JoinRight

	// JoinFull is a full outer join, where every row of both sides is kept, and either
	// side's columns are NULL where it has no match.
	JoinFull = ast.JoinFull

	// JoinCross is a cross join, which gives every pairing of the two sides, with no
	// condition to drop a row and no side made nullable.
	JoinCross = ast.JoinCross
)

type (
	// JoinSides is a set of the sides of a join.
	JoinSides = ast.JoinSides

	// JoinKind describes how a join preserves rows from its two sides.
	//
	// The analyser uses those properties to determine nullability, allowing dialect-specific
	// joins to share the same resolution rules.
	JoinKind = ast.JoinKind
)

// EncloseGroup relabels the tables of a parenthesised join group that an outer join
// brings in.
//
// Under an outer join that can leave the group missing, every table of the group may be
// NULL whatever join brought it into the group, so each join, derived table and table
// function inside the group takes the outer join's kind. Under any other outer join the
// group keeps its own joins.
//
// Takes outer (JoinKind) which is the join that brings the group in.
// Takes joins ([]JoinClause) which are the group's joins, relabelled in place.
// Takes derived ([]RawDerivedTableReference) which are the group's derived tables,
// relabelled in place.
// Takes functions ([]RawTableValuedFunctionReference) which are the group's table
// functions, relabelled in place.
func EncloseGroup(outer JoinKind, joins []JoinClause, derived []RawDerivedTableReference, functions []RawTableValuedFunctionReference) {
	ast.EncloseGroup(outer, joins, derived, functions)
}
