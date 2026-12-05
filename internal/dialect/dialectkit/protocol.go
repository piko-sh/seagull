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
	"context"
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
)

// DDLCheck names a preflight operation whose error order is part of the dialect contract.
type DDLCheck uint8

const (
	// CheckBoundary refuses a missing statement separator.
	CheckBoundary DDLCheck = iota

	// CheckSize refuses a handled statement whose tokens exceed the parser budget.
	CheckSize
)

// Protocol defines the shared DDL grammar callbacks for a dialect. Each invocation
// supplies its own dialect instance and statement.
type Protocol[E any, S ast.ParsedStatementRaw, P any] struct {
	// Ready checks cancellation and initialisation in the dialect's order.
	Ready func(context.Context, E) error

	// Handles reports whether the dialect has a DDL grammar for the statement.
	Handles func(E, S) bool

	// Boundary checks for a missing separator between statements.
	Boundary func(context.Context, E, S) error

	// Size checks the retained token window.
	Size func(E, S) error

	// Parser creates a guarded cursor and prepares it for this grammar.
	Parser func(context.Context, E, S) (P, error)

	// Run invokes the grammar for a handled statement.
	Run func(E, S, P) (*ast.SchemaChange, error)

	// End verifies the statement terminator unless the grammar consumed it itself.
	End func(P, S) error

	// Syntax reads the first error latched by the parser.
	Syntax func(P) error

	// After finishes a successful mutation, including dialect post-parse hooks.
	After func(E, S, P, *ast.SchemaChange) (*ast.SchemaChange, error)

	// Unhandled handles statements outside the DDL grammar when the dialect observes them.
	Unhandled func(context.Context, E, S) (*ast.SchemaChange, error)

	// Failed returns the dialect's result when a handler or its end check fails.
	Failed func(*ast.SchemaChange, error) (*ast.SchemaChange, error)

	// Operation names the DDL entry point when a panic is recovered.
	Operation string

	// Checks preserves the order in which overlapping boundary and size errors are reported.
	Checks [2]DDLCheck
}

// ApplyDDL recovers parser panics, verifies the statement owner, runs the dialect's
// preflight checks and applies the selected grammar.
//
// Takes engine (E) which holds the configuration for this run.
// Takes statement (ast.ParsedStatement) which contains the dialect-native statement.
// Takes protocol (*Protocol[E, S, P]) which holds the immutable grammar entry points.
//
// Returns mutation (*ast.SchemaChange) which describes the schema changes.
// Returns err (error) when a check, parser or hook fails.
func ApplyDDL[E any, S ast.ParsedStatementRaw, P any](ctx context.Context, engine E, statement ast.ParsedStatement, protocol *Protocol[E, S, P]) (mutation *ast.SchemaChange, err error) {
	defer func() { Recover(ctx, protocol.Operation, recover(), &mutation, &err) }()
	parsed, ok := statement.Raw.(S)
	if !ok {
		return nil, fmt.Errorf("%w: %T", dialect.ErrForeignStatement, statement.Raw)
	}
	if err := protocol.Ready(ctx, engine); err != nil {
		return nil, err
	}
	handled := protocol.Handles(engine, parsed)
	for _, check := range protocol.Checks {
		switch check {
		case CheckBoundary:
			err = protocol.Boundary(ctx, engine, parsed)
		case CheckSize:
			if handled {
				err = protocol.Size(engine, parsed)
			}
		}
		if err != nil {
			return nil, err
		}
	}
	if !handled {
		if protocol.Unhandled != nil {
			return protocol.Unhandled(ctx, engine, parsed)
		}
		return nil, nil
	}
	return protocol.apply(ctx, engine, parsed)
}

// apply runs the selected DDL grammar and completes its mutation.
//
// Takes engine (E) which owns the parser configuration.
// Takes parsed (S) which has passed the preflight checks.
//
// Returns *ast.SchemaChange which is the grammar's result.
// Returns error when the parser, end check or hook fails.
func (p *Protocol[E, S, P]) apply(ctx context.Context, engine E, parsed S) (*ast.SchemaChange, error) {
	parser, err := p.Parser(ctx, engine, parsed)
	if err != nil {
		return nil, err
	}
	mutation, err := p.Run(engine, parsed, parser)
	if err == nil {
		err = p.End(parser, parsed)
	}
	if syntax := p.Syntax(parser); syntax != nil {
		return nil, syntax
	}
	if err != nil {
		if p.Failed != nil {
			return p.Failed(mutation, err)
		}
		return mutation, err
	}
	if p.After != nil {
		return p.After(engine, parsed, parser, mutation)
	}
	return mutation, nil
}

// UnsupportedTypeComment rejects the standalone COMMENT ON TYPE grammar on dialects
// without it. Other statements outside their DDL grammar pass through.
//
// Takes tokens ([]Token[K]) which are the statement's tokens.
// Takes word (K) which is the dialect's unquoted keyword token kind.
//
// Returns error which locates the unsupported command at its first keyword.
func UnsupportedTypeComment[K comparable](tokens []Token[K], word K) error {
	for index, keyword := range [...]string{"COMMENT", "ON", "TYPE"} {
		if index >= len(tokens) || !tokens[index].IsKeyword(word, keyword) {
			return nil
		}
	}
	return NewParseError(tokens[0], "COMMENT ON TYPE is unsupported")
}

// DiscardFailedMutation drops a partial mutation returned with a syntax error.
//
// Takes err (error) which prevented a complete mutation.
//
// Returns *ast.SchemaChange which is nil.
// Returns error which is the original failure.
func DiscardFailedMutation(_ *ast.SchemaChange, err error) (*ast.SchemaChange, error) {
	return nil, err
}

// TokenWindow is the source range and tokens retained by the splitter. A statement over
// budget has a complete source range and a truncated token slice.
type TokenWindow[K comparable] struct {
	// Source is the entire script, indexed by the token positions.
	Source string

	// Tokens is the retained prefix of the statement.
	Tokens []Token[K]

	// Start is the inclusive byte offset of the statement.
	Start int

	// End is its exclusive byte offset.
	End int

	// Truncated reports that more tokens occurred after the retained prefix.
	Truncated bool
}

// CheckRunOn reports a missing statement separator. A truncated window is scanned again
// from the source text one token at a time.
//
// Takes rules (*RunOnRules[K]) which selects the grammar, or nil to skip the check.
// Takes eof (K) which identifies the end of the token stream.
// Takes tokenise (StatementTokeniser[K]) which reads the complete range when needed.
//
// Returns error when the source runs into a second statement or reading it fails.
func (w TokenWindow[K]) CheckRunOn(ctx context.Context, rules *RunOnRules[K], eof K, tokenise StatementTokeniser[K]) error {
	if rules == nil {
		return nil
	}
	var next Token[K]
	var found bool
	if w.Truncated {
		var err error
		next, found, err = RunOnStream(ctx, w.Source, tokenise(w.Source, w.Start, w.End), eof, *rules)
		if err != nil {
			return err
		}
	} else {
		next, found = RunOnStatement(w.Source, w.Tokens, *rules)
	}
	if !found {
		return nil
	}
	return NewParseError(next, "a semicolon is missing before "+strings.ToUpper(next.Value)+": the statement runs on into the next one")
}
