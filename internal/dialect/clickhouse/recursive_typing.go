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

package clickhouse

const (
	// recursiveTypingMajor and recursiveTypingMinor name the first release that widens a
	// recursive CTE's types, 26.5.
	recursiveTypingMajor = 26

	// recursiveTypingMinor is the first ClickHouse 26.x minor version that widens recursive
	// CTE types.
	recursiveTypingMinor = 5

	// defaultRecursiveTypeSteps is the default of recursive_cte_max_steps_in_type_inference.
	defaultRecursiveTypeSteps = 10
)

// recursiveTypeSteps returns the default number of recursive CTE type inference rounds.
//
// ClickHouse uses ten rounds from 26.5 onward. Older releases keep the anchor types.
//
// Returns int which is 10 from 26.5 and 0 before.
func (engine *Dialect) recursiveTypeSteps() int {
	if !engine.serverVersion.AtLeast(recursiveTypingMajor, recursiveTypingMinor) {
		return 0
	}
	return defaultRecursiveTypeSteps
}
