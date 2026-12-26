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

package harness

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/internal/testkit/fuzzaccept"
	"seagull.sh/seagull/internal/testkit/fuzzmodels"
)

const (
	// acceptanceMigration is the migration that creates the seeds' tables.
	acceptanceMigration = "migrations/0001_acceptance.up.sql"

	// acceptanceBudgetUnit is the number of statements one input budget covers.
	acceptanceBudgetUnit = 50

	// acceptanceReportLimit bounds the disagreements one input reports in full.
	acceptanceReportLimit = 12

	// acceptanceCorpusDirectory is where a minimised disagreement is saved, under the
	// suite's package.
	acceptanceCorpusDirectory = "testdata/fuzz"

	// acceptanceDigestBytes is how much of an input's digest its file name holds.
	acceptanceDigestBytes = 8

	// acceptanceCorpusMode is the permission of a saved input.
	acceptanceCorpusMode = 0o600

	// acceptanceDirectoryMode is the permission of the saved inputs' directory.
	acceptanceDirectoryMode = 0o750
)

var (
	// clickHousePlaceholder matches a ClickHouse query parameter and its type.
	clickHousePlaceholder = regexp.MustCompile(`\{(\w+):(\w+)\}`)

	// clickHouseStringEscaper escapes the backslashes and quotes of a ClickHouse string
	// literal.
	clickHouseStringEscaper = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

	// errUnknownInsertColumn reports an INSERT column list naming a column its target lacks,
	// which the server refuses.
	errUnknownInsertColumn = errors.New("the INSERT names a column its target lacks")
)

// acceptanceVerdict is what Seagull and the server say of one statement.
type acceptanceVerdict struct {
	// server is the server's refusal, or nil when it accepts the statement.
	server error

	// refusal is Seagull's refusal, or empty when it accepts the statement.
	refusal string

	// warning is Seagull's first warning, or empty.
	warning string

	// candidate is the statement.
	candidate fuzzaccept.Candidate
}

// disagrees reports whether Seagull and the server disagree.
//
// A statement the server refuses and Seagull accepts with a warning agrees, since the
// warning tells the user, as Seagull warns of a name it cannot resolve rather than
// refusing it.
//
// Returns bool which is true when one of them refuses a statement the other takes.
func (verdict *acceptanceVerdict) disagrees() bool {
	if verdict.server == nil {
		return verdict.refusal != ""
	}
	return verdict.refusal == "" && verdict.warning == ""
}

// direction names which side refuses.
//
// Returns acceptanceDirection which says whether Seagull is the stricter side.
func (verdict *acceptanceVerdict) direction() acceptanceDirection {
	if verdict.refusal != "" {
		return seagullStricter
	}
	return seagullLaxer
}

// acceptanceJudge asks Seagull and the server about statements.
type acceptanceJudge struct {
	// database holds the seeds' tables.
	database *sql.DB

	// suite supplies the dialect.
	suite FuzzSuite
}

// judge asks Seagull and the server about each statement.
//
// Takes candidates ([]fuzzaccept.Candidate) which are the statements.
//
// Returns []acceptanceVerdict which holds one verdict per statement, in order.
// Returns error when Seagull cannot run at all or the input's deadline passes.
func (judge *acceptanceJudge) judge(ctx context.Context, candidates []fuzzaccept.Candidate) ([]acceptanceVerdict, error) {
	statements := make([]parityStatement, 0, len(candidates))
	for _, candidate := range candidates {
		command := "exec"
		if candidate.Rows {
			command = "many"
		}
		statements = append(statements, parityStatement{Label: candidate.SQL, SQL: candidate.SQL, Command: command})
	}
	migrations := fstest.MapFS{acceptanceMigration: {Data: []byte(strings.Join(fuzzaccept.Schema(judge.suite.Engine), ";\n") + ";\n")}}
	refusals, warnings, err := seagullRefusals(ctx, judge.suite, migrations, statements)
	if err != nil {
		return nil, fmt.Errorf("asking Seagull about %d statements: %w", len(statements), err)
	}
	verdicts := make([]acceptanceVerdict, 0, len(candidates))
	for index, candidate := range candidates {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("judging %d statements: %w", len(candidates), context.Cause(ctx))
		}
		server, err := serverVerdict(ctx, judge.database, judge.suite.Engine, candidate.SQL)
		if err != nil {
			return nil, err
		}
		verdicts = append(verdicts, acceptanceVerdict{server: server, refusal: refusals[index], warning: warnings[index], candidate: candidate})
	}
	return verdicts, nil
}

// minimise drops each mutation that the disagreement does not need, keeping the same side
// as the stricter one.
//
// Takes model (fuzzaccept.Model) which supplies the seed.
// Takes verdict (*acceptanceVerdict) which is the disagreement.
//
// Returns acceptanceVerdict which is the disagreement with the fewest mutations found.
// Returns error when Seagull cannot run at all or the input's deadline passes.
func (judge *acceptanceJudge) minimise(ctx context.Context, model fuzzaccept.Model, verdict *acceptanceVerdict) (acceptanceVerdict, error) {
	best := *verdict
	for index := range slices.Backward(best.candidate.Mutations) {
		if ctx.Err() != nil {
			return best, fmt.Errorf("minimising %q: %w", best.candidate.SQL, context.Cause(ctx))
		}
		mutations := slices.Concat(best.candidate.Mutations[:index], best.candidate.Mutations[index+1:])
		verdicts, err := judge.judge(ctx, []fuzzaccept.Candidate{model.Candidate(mutations)})
		if err != nil {
			return best, err
		}
		smaller := verdicts[0]
		if smaller.disagrees() && smaller.direction() == verdict.direction() && allowedDifference(judge.suite.Engine, &smaller) == "" {
			best = smaller
		}
	}
	return best, nil
}

// FuzzAcceptance fails where Seagull and the server disagree on a mutated statement.
//
// Seagull parses and analyses each statement as the generator does, and the server only
// prepares or explains it. A difference listed in acceptanceDifferences is allowed, and a
// warning from Seagull counts as flagging the statement. A disagreement is minimised and
// its input saved under testdata/fuzz.
//
// Takes f (*testing.F) which registers the seeds and the fuzz target.
// Takes suite (FuzzSuite) which supplies the dialect and a database.
func FuzzAcceptance(f *testing.F, suite FuzzSuite) {
	f.Helper()
	fuzzmodels.RunFuzz(f, suite.Engine, fuzzmodels.Acceptance, func(t *testing.T, _ []byte, model fuzzaccept.Model) {
		checkAcceptance(t, suite, model)
	})
}

// checkAcceptance judges every statement an input makes and reports the disagreements
// that are not allowed.
//
// Takes t (*testing.T) which reports the disagreements.
// Takes suite (FuzzSuite) which supplies the dialect and a database.
// Takes model (fuzzaccept.Model) which is the decoded input.
func checkAcceptance(t *testing.T, suite FuzzSuite, model fuzzaccept.Model) {
	t.Helper()
	candidates := model.Candidates()
	ctx, cancel := withScaledBudget(t.Context(), BudgetInput, len(candidates), acceptanceBudgetUnit, errFuzzInputDeadline)
	defer cancel()
	judge := acceptanceJudge{suite: suite, database: suite.Open(t)}
	fuzzApply(ctx, t, judge.database, fuzzaccept.Schema(suite.Engine))
	verdicts, err := judge.judge(ctx, candidates)
	require.NoError(t, err)
	var reports []string
	for index := range verdicts {
		verdict := &verdicts[index]
		if !verdict.disagrees() || allowedDifference(suite.Engine, verdict) != "" {
			continue
		}
		minimal, err := judge.minimise(ctx, model, verdict)
		require.NoError(t, err)
		reports = append(reports, describeDisagreement(t, suite.Engine, model, minimal))
		if len(reports) == acceptanceReportLimit {
			break
		}
	}
	if len(reports) > 0 {
		t.Errorf("Seagull and %s disagree on %d of %d statements from seed %d:\n\n%s", suite.Engine, len(reports), len(candidates),
			model.SeedIndex, strings.Join(reports, "\n\n"))
	}
}

// describeDisagreement saves a disagreement's input and describes it.
//
// Takes t (*testing.T) which names the fuzz target and reports a failed save.
// Takes engine (string) which names the engine.
// Takes model (fuzzaccept.Model) which supplies the seed.
// Takes verdict (acceptanceVerdict) which is the minimised disagreement.
//
// Returns string which describes it, with the input that reproduces it.
func describeDisagreement(t *testing.T, engine string, model fuzzaccept.Model, verdict acceptanceVerdict) string {
	t.Helper()
	server := "accepts it"
	if verdict.server != nil {
		server = "refuses it: " + firstLine(verdict.server.Error())
	}
	seagull := "accepts it"
	if verdict.refusal != "" {
		seagull = "refuses it: " + verdict.refusal
	} else if verdict.warning != "" {
		seagull = "accepts it with a warning: " + verdict.warning
	}
	saved, err := saveAcceptanceInput(t, verdict.candidate.Input)
	if err != nil {
		saved = "not saved: " + err.Error()
	}
	return fmt.Sprintf("%s\n  from seed %d by %s\n  %s %s\n  Seagull %s\n  input %#v (%s)", verdict.candidate.SQL, model.SeedIndex,
		fuzzaccept.Describe(verdict.candidate.Mutations), engine, server, seagull, verdict.candidate.Input, saved)
}

// saveAcceptanceInput saves an input in the Go fuzz corpus of the running target, so go
// test replays it.
//
// Takes t (*testing.T) which names the fuzz target.
// Takes input ([]byte) which is the input.
//
// Returns string which is the saved file's path.
// Returns error when the file cannot be written.
func saveAcceptanceInput(t *testing.T, input []byte) (string, error) {
	t.Helper()
	target, _, _ := strings.Cut(t.Name(), "/")
	digest := sha256.Sum256(input)
	directory := filepath.Join(acceptanceCorpusDirectory, target)
	if err := os.MkdirAll(directory, acceptanceDirectoryMode); err != nil {
		return "", fmt.Errorf("creating %s: %w", directory, err)
	}
	path := filepath.Join(directory, "minimised-"+hex.EncodeToString(digest[:acceptanceDigestBytes]))
	if err := os.WriteFile(path, fmt.Appendf(nil, "go test fuzz v1\n[]byte(%q)\n", input), acceptanceCorpusMode); err != nil {
		return "", fmt.Errorf("writing %s: %w", path, err)
	}
	return path, nil
}

// firstLine returns the first line of a message.
//
// Takes message (string) which is the message.
//
// Returns string which is its first line.
func firstLine(message string) string {
	line, _, _ := strings.Cut(message, "\n")
	return line
}

// serverVerdict asks the server whether it accepts a statement, without running it.
//
// Takes database (*sql.DB) which holds the seeds' tables.
// Takes engine (string) which names the engine.
// Takes statement (string) which is the statement.
//
// Returns error which is the server's refusal, or nil when it accepts the statement.
// Returns error which is non-nil when the deadline passed, so no verdict was reached.
func serverVerdict(ctx context.Context, database *sql.DB, engine, statement string) (refusal, err error) {
	if engine == engineprofile.ClickHouse {
		refusal = clickHouseVerdict(ctx, database, statement)
	} else {
		refusal = engineChecks(ctx, database, engine, "", statement)
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("asking %s about %q: %w", engine, statement, context.Cause(ctx))
	}
	if errors.Is(refusal, errFuzzStatementDeadline) {
		return nil, fmt.Errorf("asking %s about %q: %w", engine, statement, refusal)
	}
	return refusal, nil
}

// clickHouseVerdict asks a ClickHouse server, which prepares nothing, about a statement.
//
// It explains the pipeline of an INSERT, then reads the rows of an INSERT ... VALUES with
// the Values format, since the parser leaves them to the format reader. It reads the
// syntax of a CREATE statement and plans the query it is made from, and it plans any
// other statement.
//
// Takes database (*sql.DB) which holds the seeds' tables.
// Takes statement (string) which is the statement.
//
// Returns error which is the server's refusal, or nil when it accepts the statement.
func clickHouseVerdict(ctx context.Context, database *sql.DB, statement string) error {
	arguments := clickHouseArguments(statement)
	first, _, _ := strings.Cut(statement, " ")
	switch strings.ToUpper(first) {
	case "INSERT":
		insert, values := fuzzaccept.SplitValuesInsert(statement)
		if !values {
			return explainClickHouse(ctx, database, "EXPLAIN PIPELINE "+statement, arguments)
		}
		if err := explainClickHouse(ctx, database, "EXPLAIN PIPELINE "+insert.Head, arguments); err != nil {
			return err
		}
		return clickHouseRows(ctx, database, insert)
	case "CREATE":
		if err := explainClickHouse(ctx, database, "EXPLAIN AST "+statement, arguments); err != nil {
			return err
		}
		if query, found := fuzzaccept.CreateQuery(statement); found {
			return explainClickHouse(ctx, database, "EXPLAIN PLAN "+query, arguments)
		}
		return nil
	default:
		return explainClickHouse(ctx, database, "EXPLAIN PLAN "+statement, arguments)
	}
}

// clickHouseRows reads an INSERT's rows with the Values format of its target's columns.
//
// The driver binds the parameters of VALUES rows, so they are read as the values bound;
// rows after FORMAT Values are raw data the server reads as they stand.
//
// Takes database (*sql.DB) which holds the target.
// Takes insert (fuzzaccept.ValuesInsert) which is the split statement.
//
// Returns error which is the format reader's refusal, or nil.
func clickHouseRows(ctx context.Context, database *sql.DB, insert fuzzaccept.ValuesInsert) error {
	structure, err := clickHouseStructure(ctx, database, insert)
	if err != nil {
		return err
	}
	rows := insert.Rows
	if !strings.HasSuffix(insert.Head, "Values") {
		rows = clickHousePlaceholder.ReplaceAllStringFunc(rows, func(placeholder string) string {
			return clickHouseLiteral(clickHousePlaceholder.FindStringSubmatch(placeholder)[2])
		})
	}
	query := "EXPLAIN PLAN SELECT * FROM format(Values, " + clickHouseString(structure) + ", " + clickHouseString(rows) + ")"
	return explainClickHouse(ctx, database, query, nil)
}

// clickHouseStructure spells the names and types of the columns an INSERT fills.
//
// Takes database (*sql.DB) which holds the target.
// Takes insert (fuzzaccept.ValuesInsert) which names the target and its column list.
//
// Returns string which is the structure, such as "id Int64, v String".
// Returns error when the columns cannot be read or the column list names one the target
// lacks.
func clickHouseStructure(ctx context.Context, database *sql.DB, insert fuzzaccept.ValuesInsert) (string, error) {
	ctx, cancel := withBudget(ctx, BudgetStatement, errFuzzStatementDeadline)
	defer cancel()
	rows, err := database.QueryContext(ctx, "SELECT name, type FROM system.columns WHERE database = currentDatabase() AND table = ? ORDER BY position", insert.Target)
	if err != nil {
		return "", fmt.Errorf("reading the columns of %s: %w", insert.Target, err)
	}
	defer func() { _ = rows.Close() }()
	types := map[string]string{}
	var order []string
	for rows.Next() {
		var name, columnType string
		if err := rows.Scan(&name, &columnType); err != nil {
			return "", fmt.Errorf("reading a column of %s: %w", insert.Target, err)
		}
		types[name] = columnType
		order = append(order, name)
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("reading the columns of %s: %w", insert.Target, err)
	}
	if insert.Columns != nil {
		order = insert.Columns
	}
	fields := make([]string, 0, len(order))
	for _, name := range order {
		columnType, known := types[name]
		if !known {
			return "", fmt.Errorf("%w: %s has no column %s", errUnknownInsertColumn, insert.Target, name)
		}
		fields = append(fields, name+" "+columnType)
	}
	return strings.Join(fields, ", "), nil
}

// explainClickHouse runs an EXPLAIN on a ClickHouse server.
//
// Takes database (*sql.DB) which is connected to the server.
// Takes query (string) which is the EXPLAIN statement.
// Takes arguments ([]any) which bind the statement's query parameters.
//
// Returns error which is the server's refusal, or nil.
func explainClickHouse(ctx context.Context, database *sql.DB, query string, arguments []any) error {
	ctx, cancel := withBudget(ctx, BudgetStatement, errFuzzStatementDeadline)
	defer cancel()
	rows, err := database.QueryContext(ctx, query, arguments...)
	if err != nil {
		return err
	}
	closeErr := rows.Close()
	return errors.Join(rows.Err(), closeErr)
}

// clickHouseArguments binds a value of its type to each query parameter of a statement.
//
// Takes statement (string) which is the statement.
//
// Returns []any which holds one named argument per distinct parameter.
func clickHouseArguments(statement string) []any {
	var arguments []any
	seen := map[string]bool{}
	for _, match := range clickHousePlaceholder.FindAllStringSubmatch(statement, -1) {
		if seen[match[1]] {
			continue
		}
		seen[match[1]] = true
		var value any = int64(1)
		if match[2] == "String" {
			value = "x"
		}
		arguments = append(arguments, sql.Named(match[1], value))
	}
	return arguments
}

// clickHouseLiteral spells a literal of a query parameter's type.
//
// Takes parameterType (string) which is the type.
//
// Returns string which is the literal.
func clickHouseLiteral(parameterType string) string {
	if parameterType == "String" {
		return "'x'"
	}
	return "1"
}

// clickHouseString quotes text as a ClickHouse string literal.
//
// Takes text (string) which is the text.
//
// Returns string which is the literal.
func clickHouseString(text string) string {
	return "'" + clickHouseStringEscaper.Replace(text) + "'"
}
