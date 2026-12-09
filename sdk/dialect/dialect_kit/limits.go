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

const (
	// DefaultMaxParseDepth is how deep a statement may nest, in subqueries, parentheses and
	// other recursive constructs, when a dialect sets no depth of its own.
	DefaultMaxParseDepth = dialectkit.DefaultMaxParseDepth

	// DefaultMaxTokensPerStatement is how many tokens one statement may hold when a dialect
	// sets no budget of its own.
	DefaultMaxTokensPerStatement = dialectkit.DefaultMaxTokensPerStatement

	// MaxParseDepthCeiling is the deepest parse depth a dialect accepts. A deeper limit
	// would let a nested statement exhaust the goroutine's stack before the limit stopped
	// it.
	MaxParseDepthCeiling = dialectkit.MaxParseDepthCeiling

	// MaxTokensPerStatementCeiling is the largest per-statement token budget a dialect
	// accepts.
	MaxTokensPerStatementCeiling = dialectkit.MaxTokensPerStatementCeiling
)

type (
	// Limits holds a dialect's parse limits. A field that is not positive selects the
	// default, and one above its ceiling is held at the ceiling.
	Limits = dialectkit.Limits
)
