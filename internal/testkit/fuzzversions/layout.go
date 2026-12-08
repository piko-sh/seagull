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

package fuzzversions

import (
	"iter"
	"maps"
	"slices"
)

// Layout describes the bytes a structural reduction must retain in a saved format.
type Layout struct {
	// protected lists byte offsets whose entire value must survive reduction.
	protected []int

	// Prefix counts the initial bytes that cannot be truncated.
	Prefix int

	// flagged marks layouts whose fourth byte contains an execution-mode flag.
	flagged bool
}

// Protects reports whether the entire byte at index identifies the input's variant.
//
// Takes index (int) which selects a byte offset in the input.
//
// Returns bool which reports whether reduction must preserve the entire byte.
func (layout Layout) Protects(index int) bool {
	return slices.Contains(layout.protected, index)
}

// PreservesFlag reports whether the byte's high bit selects an execution mode.
//
// Takes index (int) which selects a byte offset in the input.
//
// Returns bool which reports whether reduction must preserve the high bit.
func (layout Layout) PreservesFlag(index int) bool {
	const modeByte = 3
	return layout.flagged && index == modeByte
}

// fixed specifies the uncut prefix and the positions that cannot be simplified.
//
// Takes prefix (int) which qualifies the field names.
// Takes protected (...int) which lists the byte offsets to preserve in full.
//
// Returns Layout which describes the prefix and protected bytes.
func fixed(prefix int, protected ...int) Layout {
	return Layout{Prefix: prefix, protected: protected, flagged: false}
}

// withMode marks a format whose fourth byte carries the execution-mode flag.
//
// Returns Layout which preserves the execution-mode flag.
func (layout Layout) withMode() Layout {
	layout.flagged = true
	return layout
}

// layouts maps input format bytes to their reduction rules.
var layouts = map[byte]Layout{
	Value: fixed(8, 0, 1, 2), Grammar: fixed(8, 0, 1, 2),
	Migration: fixed(1, 0), IndexMigration: fixed(3, 0, 1, 2),
	IndexScope: fixed(3, 0, 1, 2), TypedScenario: fixed(5, 0, 1, 2).withMode(),
	Relation: fixed(5, 0, 1), History: fixed(4, 0, 1),
	Runtime: fixed(8, 0, 1, 4).withMode(), Execution: fixed(2, 0),
	Rejection: fixed(2, 0, 1), CLIWorkflow: fixed(4, 0, 1, 2, 3),
	Acceptance: fixed(3, 0, 1, 2),
}

// ReductionLayout returns the structural reduction rules of a saved input format.
//
// Takes version (byte) which selects the input format.
//
// Returns Layout which holds the reduction rules, or the zero layout for an unknown
// format.
// Returns bool which reports whether the format has reduction rules.
func ReductionLayout(version byte) (Layout, bool) {
	layout, ok := layouts[version]
	return layout, ok
}

// Layouts yields the formats that support structural reduction.
//
// Returns iter.Seq2[byte, Layout] which yields each format byte and its reduction rules.
func Layouts() iter.Seq2[byte, Layout] { return maps.All(layouts) }
