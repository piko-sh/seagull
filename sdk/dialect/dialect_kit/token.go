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
	// Token is one lexical token of a statement.
	//
	// Kind is the dialect's own classification, so each dialect keeps its own set of kinds
	// and each kit helper uses only the kinds its caller supplies. Value is the decoded text
	// a parser reads, such as an identifier without its delimiters or a string literal with
	// its escapes resolved, while Raw is the source text exactly as written. Start and End
	// are byte offsets into the text the dialect tokenised, so a parser can slice the source
	// between any two tokens rather than rebuild it.
	Token[K comparable] = dialectkit.Token[K]
)
