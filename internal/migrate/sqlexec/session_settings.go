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
	"unicode"

	"seagull.sh/seagull/internal/logging"
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
	"seagull.sh/seagull/internal/sqllex"
)

// errUnsafeSettingValue is returned when a session setting reads back as a value that
// cannot be written into the statement that restores it.
var errUnsafeSettingValue = errors.New("the session setting holds a value that cannot be restored safely")

// sessionSettings describes a setting that cannot be changed inside a transaction.
type sessionSettings = backendspec.SessionSetting

// sessionStatements returns the indexes of a file's statements that change a session
// setting the engine ignores inside a transaction.
//
// Takes statements (sqllex.StatementTokens) which holds the file's statements.
//
// Returns map[int]bool which holds the indexes, or nil when there are none.
func (e *engine) sessionStatements(statements sqllex.StatementTokens) map[int]bool {
	if e.sessionSettings == nil {
		return nil
	}
	var indexes map[int]bool
	for index, statement := range statements {
		if !e.sessionSettings.Matches(slices.Clone(statement)) {
			continue
		}
		if indexes == nil {
			indexes = make(map[int]bool)
		}
		indexes[index] = true
	}
	return indexes
}

// restoreSession restores the session setting and releases any connection pinned from the
// pool.
//
// If restoration fails, the failure is logged and the connection is discarded.
//
// Takes runner (queryRunner) which is the connection the run worked on.
// Takes connection (*sql.Conn) which is the connection taken from the pool, or nil.
// Takes restore (string) which restores the setting.
func restoreSession(ctx context.Context, runner queryRunner, connection *sql.Conn, restore string) {
	ctx, logger := logging.From(ctx)
	restoreContext, cancel := checkpointContext(ctx)
	defer cancel()
	_, restoreError := runner.ExecContext(restoreContext, restore)
	if restoreError != nil {
		logger.WarnContext(ctx, "restoring a session setting after the run failed",
			logging.ErrAttr(withContextCause(restoreContext, restoreError)))
	}
	if connection == nil {
		return
	}
	if restoreError != nil {
		discardConnection(connection)
		return
	}
	_ = connection.Close()
}

// readSessionSetting reads a session setting's value and checks that it can be written
// back into the statement that restores it.
//
// Takes runner (queryRunner) which is the connection the run works on.
// Takes settings (*sessionSettings) which says how to read the setting.
//
// Returns string which is the value read.
// Returns error when the setting cannot be read or holds anything but letters and digits.
func readSessionSetting(ctx context.Context, runner queryRunner, settings *sessionSettings) (string, error) {
	var value string
	if err := runner.QueryRowContext(ctx, settings.Read).Scan(&value); err != nil {
		return "", fmt.Errorf("reading the session setting: %w", err)
	}
	notPlain := func(character rune) bool { return !unicode.IsLetter(character) && !unicode.IsDigit(character) }
	if value == "" || strings.ContainsFunc(value, notPlain) {
		return "", fmt.Errorf("reading %q: %w", value, errUnsafeSettingValue)
	}
	return value, nil
}
