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
	"strconv"

	"seagull.sh/seagull/internal/dialect/ast"
)

// ParseWindowFrame consumes a ROWS, RANGE or GROUPS frame and reports whether it
// necessarily includes the current row. The short frame syntax ends at CURRENT ROW.
//
// Takes cursor (*Cursor[K]) which is positioned on the frame unit.
// Takes number (K) which is the dialect's numeric literal token kind.
// Takes exclusions (bool) which says whether the dialect supports EXCLUDE.
// Takes expression (func() ast.Expression) which consumes an offset expression,
// preserving the dialect's normal parameter registration.
//
// Returns bool which is true when both bounds and the exclusion keep the current row.
func ParseWindowFrame[K comparable](cursor *Cursor[K], number K, exclusions bool, expression func() ast.Expression) bool {
	cursor.Advance()
	between := cursor.MatchKeyword("BETWEEN")
	start := frameBoundKeepsCurrent(cursor, number, "PRECEDING", expression)
	end := true
	if between {
		and := cursor.MatchKeyword("AND")
		end = frameBoundKeepsCurrent(cursor, number, "FOLLOWING", expression) && and
	}
	if exclusions && cursor.MatchKeyword("EXCLUDE") {
		switch {
		case cursor.MatchKeyword("CURRENT"):
			cursor.MatchKeyword("ROW")
			return false
		case cursor.MatchKeyword("GROUP"):
			return false
		case cursor.MatchKeyword("NO"):
			return cursor.MatchKeyword("OTHERS") && start && end
		default:
			return cursor.MatchKeyword("TIES") && start && end
		}
	}
	return start && end
}

// frameBoundKeepsCurrent consumes a bound and reports whether it lies on the side of the
// current row that keeps it in the frame, or at the current row itself.
//
// Takes cursor (*Cursor[K]) which starts at the bound.
// Takes number (K) which is the numeric literal token kind.
// Takes direction (string) which is PRECEDING for a start and FOLLOWING for an end.
// Takes expression (func() ast.Expression) which consumes an offset expression.
//
// Returns bool which is true when the bound retains the current row.
func frameBoundKeepsCurrent[K comparable](cursor *Cursor[K], number K, direction string, expression func() ast.Expression) bool {
	if cursor.MatchKeyword("CURRENT") {
		return cursor.MatchKeyword("ROW")
	}
	unbounded := cursor.MatchKeyword("UNBOUNDED")
	zero := false
	nonnegative := unbounded
	if !unbounded {
		first := cursor.Current()
		start := cursor.Position
		expression()
		value, err := strconv.ParseUint(first.Value, 10, 64)
		nonnegative = cursor.Position == start+1 && first.Kind == number && err == nil
		zero = nonnegative && value == 0
	}
	if cursor.MatchKeyword(direction) {
		return nonnegative
	}
	if cursor.MatchKeyword("PRECEDING") || cursor.MatchKeyword("FOLLOWING") {
		return zero
	}
	return false
}
