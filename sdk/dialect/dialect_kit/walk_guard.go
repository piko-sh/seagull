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
	"context"

	"seagull.sh/seagull/internal/dialect/dialectkit"
)

// WalkGuard creates a cursor interrupt that limits the walk of one statement's parse.
//
// The interrupt counts every read of the stream by every Cursor it is given to, so a
// parser that starts child cursors over parts of the same statement gives them the
// parent's interrupt and the whole statement shares one budget. Every interruptInterval
// reads it checks the context, returning its cause once it is done, and the budget,
// returning ErrWalkBudget once the reads pass walkReadsFloor plus the square of the
// statement's token count. Once spent, the budget stays spent.
//
// The interrupt keeps its count without locking, so it serves one goroutine.
//
// Takes tokens (int) which is the number of tokens in the statement.
//
// Returns func() error which is the Interrupt.
func WalkGuard(ctx context.Context, tokens int) func() error {
	return dialectkit.WalkGuard(ctx, tokens)
}
