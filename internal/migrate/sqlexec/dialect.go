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

package sqlexec

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"regexp"

	"seagull.sh/seagull/internal/bookkeeping"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/logging"
	"seagull.sh/seagull/internal/sqllex"
)

const (
	// DefaultNamespace is the namespace used unless WithNamespace sets another.
	DefaultNamespace = bookkeeping.DefaultNamespace

	// requiresNoTransactionCallback names the rules' RequiresNoTransaction predicate in the
	// error a panic in it is returned as.
	requiresNoTransactionCallback = "RequiresNoTransaction"

	// proceduralBlockCallback names the rules' ProceduralBlock callback in the record a
	// panic in it is logged as.
	proceduralBlockCallback = "ProceduralBlock"
)

var (
	// ErrInvalidIdentifier is wrapped by constructor errors when WithHistoryTable or
	// WithNamespace supplies an unsafe SQL identifier, or two persisted tables would share a
	// name. Callers can match it with errors.Is.
	ErrInvalidIdentifier = errors.New("invalid SQL identifier")

	// ErrMalformedStatement is returned when migration SQL contains an unterminated string
	// literal, quoted identifier, dollar-quoted block or block comment, or an unbalanced
	// BEGIN or CASE block. It is the generator's ErrMalformedSQL, so it matches with
	// errors.Is either way, and the error also wraps the sqllex error that says where.
	ErrMalformedStatement = fault.ErrMalformedSQL

	// safeIdentifierRegex matches the conservative subset of SQL identifier syntax the
	// migrator accepts for the namespace, the migration history table name and lock keys.
	//
	// The match requires an ASCII letter or underscore start, then ASCII letters, digits, or
	// underscores, bounded to 63 characters (Postgres NAMEDATALEN minus one byte for the
	// trailing terminator). Quoted identifiers are deliberately rejected so no
	// dialect-specific quoting needs to be performed downstream.
	safeIdentifierRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,62}$`)
)

// Names lists every persisted object name a Backend uses, so contract tests and operators
// can see exactly which tables, constraints and lock keys a deployment touches.
type Names bookkeeping.Names

// RuntimeTables lists every table the migration runtime keeps, by role and name. It is
// the one list that name checks, schema tools and the generator's runtime-table filter
// read.
//
// Returns iter.Seq2[string, string] which yields each table's role and name.
func (names Names) RuntimeTables() iter.Seq2[string, string] {
	return bookkeeping.Names(names).RuntimeTables()
}

// MigrationProgress names the table that records the last statement a migration completed
// on an engine with an append-only history, so a migration that stops partway resumes
// after it rather than running its earlier statements again. It follows the history
// table's name.
//
// Returns string which is the table name.
func (names Names) MigrationProgress() string {
	return bookkeeping.Names(names).MigrationProgress()
}

// engine is the run-time SQL of one database, everything a Backend needs apart from the
// persisted names and the lock mode chosen for it.
//
// Built-in constructors and Custom both produce one, and validateEngine holds them to the
// same rules. An engine is never modified after construction, so Backends share it.
type engine struct {
	// progress records migration checkpoints in the history row or, for append-only history,
	// in a separate table.
	progress progressStore

	// placeholder renders the bind-parameter marker for a 1-based index.
	placeholder func(index int) string

	// createHistoryTable renders the idempotent DDL of the migration history table.
	createHistoryTable func(table string) string

	// createSeedTable renders the idempotent DDL of the seed history table.
	createSeedTable func(table string) string

	// createProgressTable renders the idempotent DDL of a progress table, the seed one and
	// the migration one, on an engine whose seeds and append-only migrations cannot run in a
	// transaction, and is nil elsewhere.
	createProgressTable func(table string) string

	// insertSeed renders the idempotent INSERT that records an applied seed.
	insertSeed func(table, version, name, checksum, duration string) string

	// tableExists renders the query that counts the tables named by its one bind parameter
	// in the session's current schema.
	tableExists func(tablePlaceholder string) string

	// deleteHistory renders the statement that removes one history row by version. Nil means
	// DELETE FROM <table> WHERE version = <placeholder>.
	deleteHistory func(table, versionPlaceholder string) string

	// clearSeedHistory renders the statement that empties the seed history. Nil means DELETE
	// FROM <table>.
	clearSeedHistory func(table string) string

	// split divides a migration or seed file into statements. A Custom spec's Split runs
	// under a guard that returns its panic as an error, logged through ctx's logger.
	split statementSplitter

	// qualifyTable renders a table name qualified by a schema, quoting the schema as the
	// engine quotes identifiers, and is nil when currentSchemaSQL is empty.
	qualifyTable func(schema, table string) string

	// ansiQuotesRules are the engine's lexical rules when the server's sql_mode holds
	// ANSI_QUOTES, which WithANSIQuotes selects, or nil for an engine without the mode.
	ansiQuotesRules *sqllex.Rules

	// locks builds the migration and seed locks of each supported lock mode.
	locks map[LockMode]lockFactory

	// name identifies the engine in error messages.
	name string

	// currentSchemaSQL reads the schema used for unqualified table creation. When set, each
	// run pins a session and qualifies its history tables so migration settings cannot move
	// them or reach the connection pool.
	currentSchemaSQL string

	// historyReadModifier follows the history table in the applied-versions SELECT, such as
	// " FINAL" for a ClickHouse ReplacingMergeTree, and is empty for most engines.
	historyReadModifier string

	// schemaCheckpoint is a statement run after each migration, such as DuckDB's CHECKPOINT,
	// and is empty for most engines.
	schemaCheckpoint string

	// sessionSettings describes the session settings the engine ignores inside a
	// transaction, which a migration runs outside its transaction on a connection of its
	// own, and is nil for most engines.
	sessionSettings *sessionSettings

	// rules are the engine's lexical rules. Unless a Custom spec supplies its own split,
	// they divide files into statements, and their RequiresNoTransaction predicate decides
	// which statements cannot run inside a transaction.
	rules sqllex.Rules

	// defaultLock is the lock mode used when WithLock is not given.
	defaultLock LockMode

	// transactionalDDL reports that DDL runs inside transactions, so a migration and its
	// history row commit together. When false every migration takes the non-transactional
	// path, whose progress the engine's progress store keeps.
	transactionalDDL bool

	// transactionalSeeds reports that a seed's SQL and its history row can commit together
	// in one transaction. It is separate from transactionalDDL because seeds hold data, and
	// an engine whose DDL commits implicitly can still make data and its record atomic.
	transactionalSeeds bool

	// multiStatementSeeds reports that the driver runs a whole seed file in one call.
	// Otherwise each seed is split and run statement by statement.
	multiStatementSeeds bool

	// builtinSplit is set only by in-tree providers whose split depends on immutable rules.
	builtinSplit bool
}

// requiresNoTransaction reports whether any statement cannot run inside a transaction
// under the engine's lexical rules.
//
// A panic in a custom predicate stops the check. Its stack is logged once and the
// returned error wraps *sqllex.CallbackError.
//
// Takes statements (sqllex.StatementTokens) which holds significant tokens per statement.
//
// Returns bool which is true when the rules' predicate matches a statement.
// Returns error which wraps sqllex.ErrRulesCallback when the predicate panicked.
func (e *engine) requiresNoTransaction(ctx context.Context, statements sqllex.StatementTokens) (bool, error) {
	predicate := e.rules.RequiresNoTransaction
	if predicate == nil {
		return false, nil
	}
	for index, statement := range statements {
		required, err := callRulesPredicate(ctx, predicate, statement)
		if err != nil {
			return false, fmt.Errorf("checking statement %d of %d: %w", index+1, len(statements), err)
		}
		if required {
			return true, nil
		}
	}
	return false, nil
}

// lockFactory builds a lock mode's migration and seed locks for a backend's names.
//
// Takes names (Names) which holds the lock tables, constraints and keys.
//
// Returns lockPair which holds the two locks.
type lockFactory func(names Names) lockPair

// lockPair holds a backend's migration and seed locks.
type lockPair struct {
	// migration serialises migration runs.
	migration lockStrategy

	// seed serialises seed runs, keyed apart from the migration lock.
	seed lockStrategy
}

// namesFor derives every persisted object name from a namespace.
//
// Takes namespace (string) which is the namespace prefix.
//
// Returns Names which holds the derived table, constraint and lock-key names.
func namesFor(namespace string) Names {
	return Names(bookkeeping.ForNamespace(namespace))
}

// validateIdentifier reports whether name is a safe SQL identifier that the migrator is
// willing to interpolate into DDL or advisory-lock keys.
//
// Takes name (string) which is the candidate identifier.
//
// Returns error which wraps ErrInvalidIdentifier when name fails the safe-identifier
// grammar.
func validateIdentifier(name string) error {
	if !safeIdentifierRegex.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrInvalidIdentifier, name)
	}
	return nil
}

// statementSplitter optionally returns the tokens needed to classify each statement.
type statementSplitter func(context.Context, string, *sqllex.StatementTokens) ([]string, error)

// lexicalSplitter splits SQL under the dialect's lexical rules and optionally collects
// statement tokens.
//
// Malformed SQL wraps ErrMalformedStatement and the lexical error. A rules callback panic
// logs its stack once and wraps sqllex.ErrRulesCallback instead.
//
// Takes rules (sqllex.Rules) which are the engine's lexical rules.
//
// Returns statementSplitter which yields statement text without surrounding comments,
// whitespace or terminators.
func lexicalSplitter(rules sqllex.Rules) statementSplitter {
	return func(ctx context.Context, content string, tokens *sqllex.StatementTokens) ([]string, error) {
		logged := withLoggedPanics(ctx, rules)
		var statements []sqllex.Statement
		var err error
		if tokens == nil {
			statements, err = sqllex.Split(logged, content)
		} else {
			statements, *tokens, err = sqllex.SplitWithTokens(logged, content)
		}
		if errors.Is(err, sqllex.ErrRulesCallback) {
			return nil, err
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrMalformedStatement, err)
		}
		texts := make([]string, len(statements))
		for index := range statements {
			texts[index] = statements[index].Text
		}
		return texts, nil
	}
}

// withLoggedPanics returns rules whose ProceduralBlock callback logs a panic once, with
// its stack, through ctx's logger and then panics again, so sqllex.Split still returns
// the panic as a *sqllex.CallbackError, which carries no stack.
//
// The stack is logged from the deferred function that recovered, so it still holds the
// frames that panicked.
//
// Takes rules (sqllex.Rules) which are the engine's lexical rules.
//
// Returns sqllex.Rules which are the same rules, with the callback wrapped.
func withLoggedPanics(ctx context.Context, rules sqllex.Rules) sqllex.Rules {
	procedural := rules.ProceduralBlock
	if procedural == nil {
		return rules
	}
	rules.ProceduralBlock = func(leadingWords []string) bool {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			logging.LogRecoveredPanic(ctx, "lexical rules callback "+proceduralBlockCallback, recovered)
			panic(recovered)
		}()
		return procedural(leadingWords)
	}
	return rules
}

// callRulesPredicate calls a rules' RequiresNoTransaction predicate, turning a panic in
// it into an error. The stack is logged once, from the deferred function that recovered,
// so it still holds the frames that panicked.
//
// Takes predicate (func([]sqllex.Token) bool) which is the rules' predicate.
// Takes tokens ([]sqllex.Token) which are one statement's significant tokens.
//
// Returns bool which is the predicate's answer, or false when it panicked.
// Returns error which is a *sqllex.CallbackError when the predicate panicked.
func callRulesPredicate(ctx context.Context, predicate func([]sqllex.Token) bool, tokens []sqllex.Token) (required bool, err error) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		logging.LogRecoveredPanic(ctx, "lexical rules callback "+requiresNoTransactionCallback, recovered)
		required, err = false, &sqllex.CallbackError{Value: recovered, Callback: requiresNoTransactionCallback}
	}()
	return predicate(tokens), nil
}
