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
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"seagull.sh/seagull/internal/migrate"
	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/sqllex"
)

// transactionChoice says how a run's statements meet its record.
type transactionChoice int

const (
	// inOneTransaction commits the statements and the record together.
	inOneTransaction transactionChoice = iota + 1

	// refusedInTransaction runs each statement on its own because the engine refuses one of
	// them inside a transaction.
	refusedInTransaction

	// withoutTransaction runs each statement on its own because the origin or the engine
	// asks for no transaction.
	withoutTransaction
)

// recordStep writes a run's record once its statements have run, on the runner given,
// which is the run's transaction when it has one.
type recordStep func(ctx context.Context, runner execContextRunner) error

// checkpointer records each statement a run outside a transaction completes.
type checkpointer interface {
	// checkpoint runs after the statement at index completes.
	//
	// Takes runner (execContextRunner) which is the run's connection.
	// Takes index (int) which is the statement's 0-based index.
	//
	// Returns error when the progress cannot be recorded and the run must stop.
	checkpoint(ctx context.Context, runner execContextRunner, index int) error

	// stopped runs when a statement failed or ctx ended, on a context detached from ctx's
	// cancellation and bounded by checkpointFlushTimeout.
	//
	// Takes runner (execContextRunner) which is the run's connection.
	// Takes last (int) which is the index of the last completed statement, or -1.
	//
	// Returns error when the progress cannot be recorded.
	stopped(ctx context.Context, runner execContextRunner, last int) error
}

// runProgress is how a run outside a transaction records how far it got, so one that
// stops part-way resumes after its last completed statement, and how it writes its record
// once every statement has run.
type runProgress interface {
	checkpointer

	// begin prepares the history before the first statement runs.
	//
	// Takes runner (queryRunner) which is the run's connection.
	// Takes run (statementRun) which is the run and its statements as they split now.
	//
	// Returns int which is the index of the last statement an earlier run completed, or -1
	// to start from the beginning.
	// Returns error when the history cannot be prepared or the file changed since an earlier
	// run stopped.
	begin(ctx context.Context, runner queryRunner, run statementRun) (int, error)

	// complete writes the run's record once every statement has run.
	//
	// Takes runner (queryRunner) which is the run's connection.
	//
	// Returns error when the record cannot be written.
	complete(ctx context.Context, runner queryRunner) error
}

// runOriginKind selects migration or seed execution rules.
type runOriginKind string

const (
	// migrationRunKind identifies SQL executed as a migration.
	migrationRunKind runOriginKind = "migration"

	// seedRunKind identifies SQL executed as a seed.
	seedRunKind runOriginKind = "seed"
)

// runOrigin names the file a run comes from, for its errors.
type runOrigin struct {
	// kind is "migration" or "seed".
	kind runOriginKind

	// name is the file's name.
	name string

	// noTransactionHint tells the reader how the file can ask for no transaction. It is
	// empty when the origin has no such directive.
	noTransactionHint string

	// version is the file's version.
	version int64
}

// statementRun is one migration or seed file under the shared statement protocol.
//
// It owns the split, the classification of statements, the transaction choice, the
// statement loop with its checkpoints, and where the record is written. The origin
// chooses transaction support, history recording, progress tracking and whether to send a
// seed as a single statement.
type statementRun struct {
	// start is when the run began.
	start time.Time

	// engine is the database the run executes on.
	engine *engine

	// session marks, by index, the statements that change a session setting the engine
	// ignores inside a transaction. It is nil when there are none.
	session map[int]bool

	// skip marks, by index, the statements the loop passes over, such as the session
	// statements a transactional run runs around its transaction. Nil skips none.
	skip map[int]bool

	// whole is the file's text to run in one call instead of statement by statement, or
	// empty. Only a seed whose driver runs a whole file and which keeps no progress sets it.
	whole string

	// origin names the file in errors.
	origin runOrigin

	// tokens holds each statement's significant tokens for the execution policy.
	tokens sqllex.StatementTokens

	// statements holds the file's statements in order.
	statements []string

	// resume is the index of the last statement an earlier run completed, or -1.
	resume int
}

// noProgress keeps no progress for a run outside a transaction, which therefore runs
// again from its first statement after it stops, and writes the record when it ends.
type noProgress struct {
	// record writes the run's record.
	record recordStep
}

// noCheckpoints records nothing after each statement, for a run inside a transaction.
type noCheckpoints struct{}

// migrationOrigin names a migration for its run's errors.
//
// Takes record (migrate.MigrationRecord) which is the migration.
//
// Returns runOrigin which names it.
func migrationOrigin(record migrate.MigrationRecord) runOrigin {
	return runOrigin{
		kind:              migrationRunKind,
		name:              record.Name,
		noTransactionHint: ", or mark the migration no_transaction",
		version:           record.Version,
	}
}

// seedOrigin names a seed for its run's errors.
//
// Takes record (migrate.SeedRecord) which is the seed.
//
// Returns runOrigin which names it.
func seedOrigin(record migrate.SeedRecord) runOrigin {
	return runOrigin{kind: seedRunKind, name: record.Name, noTransactionHint: "", version: record.Version}
}

// String names the origin by kind and version, as in "migration 3".
//
// Returns string which is the short name.
func (origin runOrigin) String() string {
	return fmt.Sprintf("%s %d", origin.kind, origin.version)
}

// named names the origin by kind, version and name, as in "migration 3 (add_users)".
//
// Returns string which is the full name.
func (origin runOrigin) named() string {
	return fmt.Sprintf("%s %d (%s)", origin.kind, origin.version, origin.name)
}

// newStatementRun splits a file, refuses one that controls its own transaction, and marks
// the statements that change a session setting.
//
// Takes origin (runOrigin) which names the file.
// Takes content ([]byte) which holds the file's SQL.
// Takes start (time.Time) which is when the run began.
//
// Returns statementRun which is ready to run, resuming nothing.
// Returns error when the file cannot be split, or wraps migrate.ErrTransactionControl for
// a statement that opens, ends or rolls back a transaction.
func (e *engine) newStatementRun(ctx context.Context, origin runOrigin, content []byte, start time.Time) (statementRun, error) {
	var tokens sqllex.StatementTokens
	statements, splitError := e.split(ctx, string(content), &tokens)
	if splitError != nil {
		return statementRun{}, fmt.Errorf("splitting %s statements: %w", origin, splitError)
	}
	if index := tokens.First(sqllex.ControlsTransaction); index >= 0 {
		return statementRun{}, fmt.Errorf("%s, statement %d: %w", origin.named(), index+1, migrate.ErrTransactionControl)
	}
	session, err := panicguard.RunValue(ctx, "classifying migration session settings", func() (map[int]bool, error) {
		return e.sessionStatements(tokens), nil
	})
	if err != nil {
		return statementRun{}, err
	}
	return statementRun{
		start:      start,
		engine:     e,
		session:    session,
		skip:       nil,
		whole:      "",
		origin:     origin,
		statements: statements,
		tokens:     tokens,
		resume:     -1,
	}, nil
}

// execute runs the statements and records completion in one transaction when the origin,
// backend and statements permit one.
//
// Takes runner (queryRunner) which is the connection the run works on.
// Takes allowed (bool) which is false when the origin or the engine runs no transaction.
// Takes record (recordStep) which writes the record inside the transaction.
// Takes outside (runProgress) which keeps the progress and writes the record of a run
// outside a transaction.
//
// Returns error when the engine's rules cannot classify a statement, or the run fails.
func (run statementRun) execute(ctx context.Context, runner queryRunner, allowed bool, record recordStep, outside runProgress) error {
	choice, checkError := run.chooseTransaction(ctx, allowed)
	if checkError != nil {
		return fmt.Errorf("checking whether %s can run in a transaction: %w", run.origin, checkError)
	}
	if choice == inOneTransaction {
		return run.inTransaction(ctx, runner, record)
	}
	split := run
	if choice == refusedInTransaction {
		split.whole = ""
	}
	return split.outsideTransaction(ctx, runner, outside)
}

// chooseTransaction decides how the run's statements meet its record.
//
// Takes allowed (bool) which is false when the origin or the engine runs no transaction.
//
// Returns transactionChoice which is the choice.
// Returns error when the engine's lexical rules panicked while reading a statement.
func (run statementRun) chooseTransaction(ctx context.Context, allowed bool) (transactionChoice, error) {
	if !allowed {
		return withoutTransaction, nil
	}
	refused, err := run.engine.requiresNoTransaction(ctx, run.tokens)
	if err != nil {
		return 0, err
	}
	if refused {
		return refusedInTransaction, nil
	}
	return inOneTransaction, nil
}

// pinSession runs the rest of the run on one connection when it changes a session
// setting, and reads the setting so it can be restored after. The connection is the one
// the run already works on, or one taken from the pool for the run.
//
// Takes base (*runSession) which identifies the lock, names and current work connection.
//
// Returns *runSession which runs this file on the appropriate connection.
// Returns func() which restores the setting and releases a connection taken from the
// pool. Call it once the run has ended.
// Returns error when no connection can be taken or the setting cannot be read.
func (run statementRun) pinSession(ctx context.Context, base *runSession) (*runSession, func(), error) {
	if len(run.session) == 0 {
		return base, func() {}, nil
	}
	runner := base.runner
	settings := run.engine.sessionSettings
	var connection *sql.Conn
	if pool, isPool := runner.(*sql.DB); isPool {
		taken, err := pool.Conn(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("taking a connection for the %s's session settings: %w", run.origin.kind, err)
		}
		connection, runner = taken, taken
	}
	value, readError := readSessionSetting(ctx, runner, settings)
	if readError != nil {
		if connection != nil {
			discardConnection(connection)
		}
		return nil, nil, fmt.Errorf("before %s: %w", run.origin, readError)
	}
	active := base
	if connection != nil {
		pinned := *base
		pinned.runner = connection
		active = &pinned
	}
	restore := strings.Replace(settings.Restore, "%s", value, 1)
	return active, func() { restoreSession(ctx, runner, connection, restore) }, nil
}

// settingsAroundTransaction splits a transactional run's session statements into those it
// opens with, which run before the transaction begins, and those it closes with, which
// run after it commits.
//
// Returns []int which holds the indexes of the statements to run before.
// Returns []int which holds the indexes of the statements to run after.
// Returns error which wraps migrate.ErrSettingInsideTransaction for a session statement
// between other statements.
func (run statementRun) settingsAroundTransaction() (before, after []int, err error) {
	index := 0
	for index < len(run.statements) && run.session[index] {
		before = append(before, index)
		index++
	}
	last := len(run.statements) - 1
	for last >= index && run.session[last] {
		after = append(after, last)
		last--
	}
	slices.Reverse(after)
	for middle := index; middle <= last; middle++ {
		if run.session[middle] {
			return nil, nil, fmt.Errorf("%s, statement %d: %q runs between other statements, where the engine ignores it inside the %s's transaction. "+
				"Move it to the start or the end of the %s%s: %w",
				run.origin.named(), middle+1, strings.TrimSpace(run.statements[middle]), run.origin.kind, run.origin.kind,
				run.origin.noTransactionHint, migrate.ErrSettingInsideTransaction)
		}
	}
	return before, after, nil
}

// inTransaction runs the statements and the record in one transaction. Session statements
// at the start run before it begins and those at the end after it commits.
//
// Takes runner (queryRunner) which is the connection the run works on.
// Takes record (recordStep) which writes the run's record inside the transaction.
//
// Returns error when a statement, the record or the commit fails, joined with the failure
// to roll the transaction back when that fails too.
func (run statementRun) inTransaction(ctx context.Context, runner queryRunner, record recordStep) (err error) {
	before, after, settingsError := run.settingsAroundTransaction()
	if settingsError != nil {
		return settingsError
	}
	if executionError := run.execIndexed(ctx, runner, before); executionError != nil {
		return fmt.Errorf(executingSQLFormat, executionError)
	}
	transaction, beginError := runner.BeginTx(ctx, nil)
	if beginError != nil {
		return fmt.Errorf("beginning %s transaction: %w", run.origin.kind, beginError)
	}
	defer rollbackUnlessDone(transaction, string(run.origin.kind)+" transaction", &err)

	inside := run
	inside.skip = run.session
	if executionError := inside.execBody(ctx, transaction, noCheckpoints{}); executionError != nil {
		return executionError
	}
	if recordError := record(ctx, transaction); recordError != nil {
		return recordError
	}
	if commitError := transaction.Commit(); commitError != nil {
		return fmt.Errorf("committing %s: %w", run.origin.named(), commitError)
	}
	if executionError := run.execIndexed(ctx, runner, after); executionError != nil {
		return fmt.Errorf("executing SQL after the transaction: %w", executionError)
	}
	return nil
}

// outsideTransaction runs the statements outside a transaction after the last one an
// earlier run completed, recording each as it completes, then writes the record.
//
// A run whose record fails leaves the progress of its last statement where its progress
// keeps any, so the retry runs no statement again and only writes the record. The
// statement running when the run stopped is not recorded and runs again.
//
// Takes runner (queryRunner) which is the connection the run works on.
// Takes progress (runProgress) which keeps the run's progress and writes its record.
//
// Returns error when the progress cannot begin, or a statement, a checkpoint or the
// record fails.
func (run statementRun) outsideTransaction(ctx context.Context, runner queryRunner, progress runProgress) error {
	resume, beginError := progress.begin(ctx, runner, run)
	if beginError != nil {
		return beginError
	}
	resumed := run
	resumed.resume = resume
	if executionError := resumed.execBody(ctx, runner, progress); executionError != nil {
		return executionError
	}
	return progress.complete(ctx, runner)
}

// execBody runs the run's whole-file text in one call when it has one, and its statements
// one at a time otherwise.
//
// Takes runner (execContextRunner) which executes the SQL.
// Takes progress (checkpointer) which records each completed statement.
//
// Returns error when ctx ends, a statement fails or a checkpoint fails.
func (run statementRun) execBody(ctx context.Context, runner execContextRunner, progress checkpointer) error {
	if run.whole == "" {
		return run.execStatements(ctx, runner, progress)
	}
	if _, err := runner.ExecContext(ctx, run.whole); err != nil {
		return fmt.Errorf("executing SQL: %s: %w", run.origin, err)
	}
	return nil
}

// execStatements runs the statements after resume one at a time, passing over those
// marked to skip, and checkpoints each. It stops at the first that fails or when ctx
// ends, and then tells the progress the last statement that completed.
//
// Takes runner (execContextRunner) which executes the SQL.
// Takes progress (checkpointer) which records each completed statement.
//
// Returns error when ctx ends, a statement fails or a checkpoint fails, joined with the
// failure to record the last completed statement.
func (run statementRun) execStatements(ctx context.Context, runner execContextRunner, progress checkpointer) error {
	last := run.resume
	for index := max(run.resume+1, 0); index < len(run.statements); index++ {
		if run.skip[index] {
			continue
		}
		if cancelError := contextStopped(ctx); cancelError != nil {
			return stopRun(ctx, runner, progress, last,
				fmt.Errorf("executing SQL: %s cancelled before statement %d: %w", run.origin, index+1, cancelError))
		}
		if _, executionError := runner.ExecContext(ctx, run.statements[index]); executionError != nil {
			return stopRun(ctx, runner, progress, last,
				fmt.Errorf("executing SQL: statement %d/%d of %s: %w", index+1, len(run.statements), run.origin, executionError))
		}
		last = index
		if checkpointError := progress.checkpoint(ctx, runner, index); checkpointError != nil {
			return checkpointError
		}
	}
	return nil
}

// execIndexed runs the statements at the given indexes, in order.
//
// Takes runner (execContextRunner) which executes the SQL.
// Takes indexes ([]int) which are the statements to run.
//
// Returns error when a statement fails, naming it as execStatements does.
func (run statementRun) execIndexed(ctx context.Context, runner execContextRunner, indexes []int) error {
	for _, index := range indexes {
		if _, executionError := runner.ExecContext(ctx, run.statements[index]); executionError != nil {
			return fmt.Errorf("statement %d/%d of %s: %w", index+1, len(run.statements), run.origin, executionError)
		}
	}
	return nil
}

// begin starts from the first statement.
//
// Returns int which is always -1.
// Returns error which is always nil.
func (noProgress) begin(_ context.Context, _ queryRunner, _ statementRun) (int, error) {
	return -1, nil
}

// checkpoint records nothing.
//
// Returns error which is always nil.
func (noProgress) checkpoint(_ context.Context, _ execContextRunner, _ int) error {
	return nil
}

// stopped records nothing.
//
// Returns error which is always nil.
func (noProgress) stopped(_ context.Context, _ execContextRunner, _ int) error {
	return nil
}

// complete writes the run's record.
//
// Takes runner (queryRunner) which is the run's connection.
//
// Returns error when the record cannot be written.
func (progress noProgress) complete(ctx context.Context, runner queryRunner) error {
	return progress.record(ctx, runner)
}

// checkpoint records nothing.
//
// Returns error which is always nil.
func (noCheckpoints) checkpoint(_ context.Context, _ execContextRunner, _ int) error {
	return nil
}

// stopped records nothing.
//
// Returns error which is always nil.
func (noCheckpoints) stopped(_ context.Context, _ execContextRunner, _ int) error {
	return nil
}

// stopRun tells the progress the last statement a stopped run completed, on a context
// detached from ctx's cancellation, which has usually happened.
//
// Takes runner (execContextRunner) which executes the SQL.
// Takes progress (checkpointer) which records the last completed statement.
// Takes last (int) which is the index of the last completed statement, or -1.
// Takes cause (error) which is why the run stopped.
//
// Returns error which is cause, joined with the failure to record the progress.
func stopRun(ctx context.Context, runner execContextRunner, progress checkpointer, last int, cause error) error {
	flushContext, cancel := checkpointContext(ctx)
	defer cancel()
	if progressError := progress.stopped(flushContext, runner, last); progressError != nil {
		return errors.Join(cause, fmt.Errorf("flushing resume checkpoint: %w", progressError))
	}
	return cause
}
