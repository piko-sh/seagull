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
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/migrate"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/sqllex"
)

const (
	// customEngineName names a Custom backend whose spec gives no name.
	customEngineName = "custom"

	// maxPlaceholderIndex is the highest bind-parameter index any executor statement uses,
	// which is the last column of the history INSERT. Custom renders the markers up to it
	// once.
	maxPlaceholderIndex = insertPlaceholderStatementsHash
)

// errInvalidSpec is wrapped by the error a Custom backend records for an incomplete
// BackendSpec.
var errInvalidSpec = fmt.Errorf("invalid backend spec: %w", migrate.ErrInvalidConfig)

// BackendSpec describes a database/sql migration backend.
type BackendSpec = backendspec.BackendSpec

// AdvisoryLockSQL renders SQL for a session-scoped named lock with a bounded wait.
//
// The first column of each lock query reports 1 or true for a held lock, 0 or false
// otherwise, and NULL on error.
type AdvisoryLockSQL = backendspec.AdvisoryLockSQL

// TableLockSQL holds the SQL that acquires a lock on a table row.
type TableLockSQL = backendspec.TableLockSQL

// Custom returns the backend a BackendSpec describes, for a database engine with no
// built-in Backend. The spec and the options are validated as the built-in backends' are,
// and a problem is recorded in the Backend and returned by the executor constructors.
//
// Takes spec (BackendSpec) which describes the engine's migration SQL.
// Takes options (...BackendOption) which set the namespace, history table and lock mode.
//
// Returns Backend which is ready for NewMigrator, NewSeeder or NewExecutor.
func Custom(spec BackendSpec, options ...BackendOption) Backend { //nolint:gocritic // the public signature takes the spec by value
	base, err := engineFromSpec(&spec)
	if err != nil {
		return failedBackend(err)
	}
	return renderBackend(base, options)
}

// Builtin constructs a backend from an unmodified in-tree provider specification. Its
// splitter and procedural predicate depend only on the file and immutable rules.
//
// Takes spec (func() BackendSpec) which supplies the built-in SQL backend specification.
// Takes options (...BackendOption) which configures the backend.
//
// Returns Backend which holds the configured backend.
func Builtin(spec func() BackendSpec, options ...BackendOption) Backend {
	backend := Custom(spec(), options...)
	if backend.engine != nil {
		backend.engine.builtinSplit = true
	}
	return backend
}

// engineFromSpec converts a BackendSpec into an engine and validates it.
//
// Takes spec (*BackendSpec) which describes the engine.
//
// Returns *engine which is the validated engine.
// Returns error which wraps migrate.ErrInvalidConfig when the spec is incomplete.
func engineFromSpec(spec *BackendSpec) (*engine, error) {
	built := &engine{
		placeholder:         spec.Placeholder,
		createHistoryTable:  spec.CreateHistoryTable,
		createSeedTable:     spec.CreateSeedTable,
		createProgressTable: spec.CreateProgressTable,
		insertSeed:          spec.InsertSeed,
		tableExists:         spec.TableExists,
		deleteHistory:       spec.DeleteHistory,
		clearSeedHistory:    spec.ClearSeedHistory,
		split:               nil,
		qualifyTable:        nil,
		rules:               sqllex.CloneRules(spec.Rules),
		ansiQuotesRules:     nil,
		locks:               map[LockMode]lockFactory{LockNone: noLocks},
		name:                spec.Name,
		currentSchemaSQL:    "",
		historyReadModifier: spec.HistoryReadModifier,
		schemaCheckpoint:    spec.SchemaCheckpoint,
		sessionSettings:     nil,
		defaultLock:         spec.DefaultLock,
		transactionalDDL:    spec.TransactionalDDL,
		transactionalSeeds:  spec.TransactionalSeeds,
		progress:            rowStore{},
		multiStatementSeeds: spec.MultiStatementSeeds,
		builtinSplit:        false,
	}
	if err := configureSessions(built, spec); err != nil {
		return nil, err
	}
	if built.name == "" {
		built.name = customEngineName
	}
	if spec.AppendOnlyHistory {
		built.progress = appendOnlyStore{}
	}
	if spec.Split == nil {
		built.split = lexicalSplitter(built.rules)
	} else {
		built.split = guardedSplitter(built.name, built.rules, trimmedSplitter(spec.Split))
	}
	if built.defaultLock == 0 {
		built.defaultLock = LockNone
	}
	problems := addCustomLocks(built, spec)
	problems = append(problems, validateEngine(built))
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	return built, nil
}

// configureSessions copies the session policies into the immutable backend.
//
// Takes built (*engine) which receives the validated settings.
// Takes spec (*BackendSpec) which contains the provider's settings.
//
// Returns error when a policy lacks its query or operation.
func configureSessions(built *engine, spec *BackendSpec) error {
	if spec.ANSIQuotesRules != nil {
		built.ansiQuotesRules = new(sqllex.CloneRules(*spec.ANSIQuotesRules))
	}
	if schema := spec.SchemaSession; schema != nil {
		if schema.Query == "" || schema.Qualify == nil {
			return fmt.Errorf("%w: SchemaSession requires Query and Qualify", errInvalidSpec)
		}
		built.currentSchemaSQL, built.qualifyTable = schema.Query, schema.Qualify
	}
	if setting := spec.SessionSetting; setting != nil {
		if setting.Matches == nil || setting.Read == "" || strings.Count(setting.Restore, "%s") != 1 {
			return fmt.Errorf("%w: SessionSetting requires Matches, Read and one %%s placeholder in Restore", errInvalidSpec)
		}
		copied := *setting
		built.sessionSettings = &copied
	}
	return nil
}

// addCustomLocks adds the lock modes a spec describes to an engine, checking that each
// lock renders everything it needs.
//
// Takes built (*engine) which receives the locks.
// Takes spec (*BackendSpec) which describes them.
//
// Returns []error which holds a problem for each incomplete lock.
func addCustomLocks(built *engine, spec *BackendSpec) []error {
	var problems []error
	if spec.AdvisoryLock != nil {
		problems = append(problems, checkRenderers("AdvisoryLock", map[string]bool{
			"Wait": spec.AdvisoryLock.Wait != nil, "Try": spec.AdvisoryLock.Try != nil, "Release": spec.AdvisoryLock.Release != nil,
		}))
		built.locks[LockAdvisory] = customAdvisoryLocks(*spec.AdvisoryLock, spec.Placeholder, built.name)
	}
	if spec.TableLock != nil {
		problems = append(problems, checkRenderers("TableLock", map[string]bool{
			"Create": spec.TableLock.Create != nil, "InsertRow": spec.TableLock.InsertRow != nil,
			"Lock": spec.TableLock.Lock != nil, "TryLock": spec.TableLock.TryLock != nil,
		}))
		built.locks[LockTable] = customTableLocks(*spec.TableLock)
	}
	if spec.LeaseLock {
		built.locks[LockLease] = leaseLocks(spec.Placeholder)
	}
	for _, protocol := range spec.LockProtocols {
		mode, factory := protocolLock(protocol)
		if factory == nil {
			problems = append(problems, fmt.Errorf("%w: unknown LockProtocol %d", errInvalidSpec, protocol))
			continue
		}
		if _, used := built.locks[mode]; used {
			problems = append(problems, fmt.Errorf("%w: duplicate %s lock", errInvalidSpec, mode))
			continue
		}
		built.locks[mode] = factory
	}
	return problems
}

// protocolLock selects the executor for a native lock protocol.
//
// Takes protocol (backendspec.LockProtocol) which identifies its acquisition semantics.
//
// Returns LockMode which the protocol supplies.
// Returns lockFactory which is nil for an unrecognised protocol.
func protocolLock(protocol backendspec.LockProtocol) (LockMode, lockFactory) {
	switch protocol {
	case backendspec.PostgreSQLAdvisory:
		return LockAdvisory, postgresAdvisoryLocks
	case backendspec.PostgreSQLTable:
		return LockTable, postgresTableLocks
	case backendspec.MySQLAdvisory:
		return LockAdvisory, mysqlAdvisoryLocks
	case backendspec.CockroachDBTable:
		return LockTable, cockroachDBTableLocks
	default:
		return 0, nil
	}
}

// validateEngine checks that an engine renders everything a Backend needs and supports
// its default lock mode. The built-in engines pass it too.
//
// Takes candidate (*engine) which is the engine to check.
//
// Returns error which wraps migrate.ErrInvalidConfig naming each missing part.
func validateEngine(candidate *engine) error {
	problems := []error{checkRenderers("BackendSpec", map[string]bool{
		"Placeholder":        candidate.placeholder != nil,
		"CreateHistoryTable": candidate.createHistoryTable != nil,
		"CreateSeedTable":    candidate.createSeedTable != nil,
		"InsertSeed":         candidate.insertSeed != nil,
		"TableExists":        candidate.tableExists != nil,
		"Split":              candidate.split != nil,
	})}
	problems = append(problems, candidate.progress.validate(candidate))
	if _, supported := candidate.locks[candidate.defaultLock]; !supported {
		problems = append(problems, fmt.Errorf("%w: the default lock mode %s needs its lock SQL", errInvalidSpec, candidate.defaultLock))
	}
	return errors.Join(problems...)
}

// checkRenderers reports the renderers a spec part is missing.
//
// Takes part (string) which names the spec part.
// Takes present (map[string]bool) which records whether each required renderer is set.
//
// Returns error which wraps migrate.ErrInvalidConfig for each missing renderer, or nil.
func checkRenderers(part string, present map[string]bool) error {
	var problems []error
	for _, field := range slices.Sorted(maps.Keys(present)) {
		if !present[field] {
			problems = append(problems, fmt.Errorf("%w: %s.%s is required", errInvalidSpec, part, field))
		}
	}
	return errors.Join(problems...)
}

// customAdvisoryLocks builds the lock factory of a spec's advisory lock.
//
// Takes statements (AdvisoryLockSQL) which renders the lock's SQL.
// Takes placeholder (func(int) string) which renders the bind-parameter marker.
// Takes engineName (string) which names the engine in error messages.
//
// Returns lockFactory which builds the migration and seed locks.
func customAdvisoryLocks(statements AdvisoryLockSQL, placeholder func(int) string, engineName string) lockFactory {
	return func(names Names) lockPair {
		return lockPair{
			migration: newCustomAdvisoryLock(statements, placeholder, names.LockKey, engineName),
			seed:      newCustomAdvisoryLock(statements, placeholder, names.SeedLockKey, engineName+" seed"),
		}
	}
}

// customTableLocks builds the lock factory of a spec's table lock.
//
// Takes statements (TableLockSQL) which renders the lock's SQL.
//
// Returns lockFactory which builds the migration and seed locks.
func customTableLocks(statements TableLockSQL) lockFactory {
	return func(names Names) lockPair {
		return lockPair{
			migration: newTableLock(statements, names.MigrationLock, names.MigrationLockConstraint, "migration table"),
			seed:      newTableLock(statements, names.SeedLock, names.SeedLockConstraint, "seed table"),
		}
	}
}

// trimmedSplitter wraps a spec's splitter so that its statements are trimmed of
// surrounding whitespace and blank ones are dropped, as the built-in splitters return
// them, so statement indices never count a statement that does not run.
//
// Takes split (func(string) ([]string, error)) which is the spec's splitter.
//
// Returns func(string) ([]string, error) which returns the non-blank statements.
func trimmedSplitter(split func(content string) ([]string, error)) func(content string) ([]string, error) {
	return func(content string) ([]string, error) {
		statements, err := split(content)
		if err != nil {
			return nil, err
		}
		kept := make([]string, 0, len(statements))
		for _, statement := range statements {
			if trimmed := strings.TrimSpace(statement); trimmed != "" {
				kept = append(kept, trimmed)
			}
		}
		return kept, nil
	}
}

// failedBackend returns the Backend Custom builds for a spec it cannot use.
//
// Takes err (error) which is why the spec cannot be used.
//
// Returns Backend which records err for the executor constructors to return.
func failedBackend(err error) Backend {
	return Backend{err: err, sql: nil, engine: nil, migrationLock: nil, seedLock: nil, names: namesFor(DefaultNamespace), lockMode: 0}
}

// renderBackend applies options and renders the lock and unqualified bookkeeping SQL for
// a custom backend.
//
// Renderer panics are recovered, logged once with their stack through the default logger,
// and stored in the Backend. Executor constructors then report them before a migration
// can acquire the lock.
//
// Takes base (*engine) which is the validated Custom engine.
// Takes options ([]BackendOption) which configure the backend.
//
// Returns Backend which is the configured backend, or one recording an error wrapping
// migrate.ErrInvalidConfig when a renderer panicked.
func renderBackend(base *engine, options []BackendOption) (backend Backend) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		panicError := panicguard.Recovered(context.Background(), "rendering the "+base.name+" backend's SQL", recovered)
		backend = failedBackend(fmt.Errorf("%w: %w", errInvalidSpec, panicError))
	}()
	return buildBackend(base, options)
}

// guardedSplitter converts a custom splitter panic to an error matching ErrPanic and logs
// its stack once.
//
// Takes engineName (string) which names the engine in the error.
// Takes rules (sqllex.Rules) which supplies the dialect's lexical rules.
// Takes split (func(content string) ([]string, error)) which is the spec's splitter.
//
// Returns statementSplitter which is the guarded splitter.
func guardedSplitter(engineName string, rules sqllex.Rules, split func(content string) ([]string, error)) statementSplitter {
	operation := engineName + " backend Split"
	return func(ctx context.Context, content string, tokens *sqllex.StatementTokens) ([]string, error) {
		statements, err := panicguard.RunValue(ctx, operation, func() ([]string, error) {
			return split(content)
		})
		if err == nil && tokens != nil {
			*tokens = sqllex.TokeniseStatements(rules, statements)
		}
		return statements, err
	}
}
