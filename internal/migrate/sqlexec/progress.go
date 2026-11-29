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
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"

	"seagull.sh/seagull/internal/migrate"
)

// splitterVersion identifies the statement-splitting rules used by migration progress
// records.
//
// Increment it when statement boundaries can change so interrupted migrations cannot
// resume under incompatible rules.
const splitterVersion = 2

const (
	// progressRowPlaceholderVersion is the 1-based bind-parameter index of a progress row's
	// version.
	progressRowPlaceholderVersion = 1

	// progressRowPlaceholderChecksum is the 1-based bind-parameter index of a progress row's
	// checksum.
	progressRowPlaceholderChecksum = 2

	// progressRowPlaceholderStatement is the 1-based bind-parameter index of a progress
	// row's last_statement.
	progressRowPlaceholderStatement = 3

	// progressFinished is the last_statement a progress row records once its migration or
	// seed has run every statement, so a later run starts from the beginning.
	progressFinished = -1
)

// statementDigest accumulates the SHA-256 digest of a migration's leading statements.
// Each statement contributes its length as an eight-byte big-endian integer followed by
// its text, so no two different statement lists share an input.
type statementDigest struct {
	// hash is the running SHA-256 state.
	hash hash.Hash
}

// migrationRun holds a migration's statement run, history record and checkpoint digest.
type migrationRun struct {
	statementRun

	// digest holds the digest of the statements the run has completed, including any an
	// interrupted run completed before it.
	digest statementDigest

	// record is the migration as the Migrator passed it.
	record migrate.MigrationRecord
}

// add appends one statement to the digest.
//
// Takes statement (string) which is the statement's text.
func (digest statementDigest) add(statement string) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(statement)))
	_, _ = digest.hash.Write(length[:])
	_, _ = digest.hash.Write([]byte(statement))
}

// sum returns the digest of the statements added so far, leaving the state unchanged.
//
// Returns string which is the lowercase hexadecimal SHA-256 digest.
func (digest statementDigest) sum() string {
	return hex.EncodeToString(digest.hash.Sum(nil))
}

// progressInsertSQL renders the INSERT that appends a row to a progress table, the
// migration one or the seed one, given its version, checksum and last statement.
//
// Takes table (string) which is the progress table as the run names it.
//
// Returns string which is the statement.
func (e *engine) progressInsertSQL(table string) string {
	return fmt.Sprintf("INSERT INTO %s (version, checksum, last_statement) VALUES (%s, %s, %s)", table,
		e.placeholder(progressRowPlaceholderVersion), e.placeholder(progressRowPlaceholderChecksum), e.placeholder(progressRowPlaceholderStatement))
}

// progressReadSQL renders the SELECT that reads a version's latest progress row.
//
// Takes table (string) which is the progress table as the run names it.
//
// Returns string which is the statement, which takes the version.
func (e *engine) progressReadSQL(table string) string {
	return fmt.Sprintf("SELECT checksum, last_statement FROM %s%s WHERE version = %s", table,
		e.historyReadModifier, e.placeholder(progressRowPlaceholderVersion))
}

// resumeDigest checks that a retried migration can resume where its interrupted run
// stopped, and returns the digest of the statements that run completed.
//
// A record whose SkipUpTo is -1 resumes nothing and always passes. Otherwise the record
// must carry the current splitterVersion and the digest of the statements 0..SkipUpTo as
// they split now. Anything else means the statements it completed cannot be matched to
// the current split.
//
// Takes record (migrate.MigrationRecord) which is the migration to run.
// Takes statements ([]string) which holds its statements as the backend splits them now.
//
// Returns statementDigest which holds the digest of the statements already completed.
// Returns error which is a *migrate.ResumeMismatchError when resuming is unsafe.
func resumeDigest(record migrate.MigrationRecord, statements []string) (statementDigest, error) {
	digest := newStatementDigest()
	if record.SkipUpTo < 0 {
		return digest, nil
	}
	mismatch := &migrate.ResumeMismatchError{
		Name:                    record.Name,
		Version:                 record.Version,
		LastStatement:           record.SkipUpTo,
		RecordedSplitterVersion: record.SplitterVersion,
		SplitterVersion:         splitterVersion,
		StatementCount:          len(statements),
	}
	if record.SplitterVersion != splitterVersion || record.SkipUpTo >= len(statements) {
		return digest, mismatch
	}
	for _, statement := range statements[:record.SkipUpTo+1] {
		digest.add(statement)
	}
	if digest.sum() != record.StatementsHash {
		return digest, mismatch
	}
	return digest, nil
}

// newStatementDigest returns the digest of no statements.
//
// Returns statementDigest which is ready to add statements to.
func newStatementDigest() statementDigest {
	return statementDigest{hash: sha256.New()}
}
