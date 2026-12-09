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

package dialect_kit

import (
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

type (
	// SpanField names one clause span of dialect_ast.StatementSpans.
	SpanField = dialectkit.SpanField

	// SpanRecorder collects spans belonging to the top-level statement.
	//
	// Nested parsers use a nil recorder, whose methods do nothing, so their clauses cannot
	// overwrite the outer statement's spans.
	SpanRecorder = dialectkit.SpanRecorder
)

// NewSpanRecorder returns a recorder for the statement starting at an offset.
//
// Takes statementStart (int) which is the offset of the statement's first byte in the
// text its tokens were read from.
//
// Returns *SpanRecorder which records nothing yet.
func NewSpanRecorder(statementStart int) *SpanRecorder {
	return dialectkit.NewSpanRecorder(statementStart)
}
