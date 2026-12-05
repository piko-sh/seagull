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
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/analysis"
	"seagull.sh/seagull/sdk/dialect"
)

// PreparedTypes prepares a probe query and reads the type names the engine gives its
// placeholders, an empty name for one it leaves untyped until it is bound.
//
// Takes connection (*sql.Conn) which is the connection holding the fixture.
// Takes index (int) which is the query's position among the probes.
// Takes query (string) which is the probe query.
//
// Returns []string which holds a name for each placeholder.
// Returns bool which is false when the server rejects the query.
type PreparedTypes func(t *testing.T, connection *sql.Conn, index int, query string) ([]string, bool)

// CheckParameterTypes creates the suite's fixture tables and fails the test for each
// placeholder whose inferred type differs from the type the engine prepares it with,
// unless the allowlist holds the difference. A query the server rejects is skipped, and
// so is a placeholder the engine leaves untyped.
//
// Takes t (*testing.T) which reports a failed check.
// Takes suite (*TypeSuite) which describes the database, the dialect and the probes. Its
// Probe is not used and its Parse reads the prepared type names.
// Takes prepare (PreparedTypes) which reads the engine's placeholder types.
func CheckParameterTypes(t *testing.T, suite *TypeSuite, prepare PreparedTypes) {
	t.Helper()

	VisitPreparedQueries(t, suite, func(conn *sql.Conn, index int, query string, analysed *analysis.Query, messages []string) {
		names, prepared := prepare(t, conn, index, query)
		if !prepared {
			return
		}
		var types []dialect.SQLType
		if analysed != nil {
			types = make([]dialect.SQLType, len(analysed.Parameters))
			for i := range analysed.Parameters {
				types[i] = analysed.Parameters[i].SQLType
			}
		}
		compareParameters(t, suite, query, types, names, messages)
	})
}

// VisitPreparedQueries supplies one live connection to the fixture and the analysis of
// each query. A protocol with separate parameter and result definitions can check both.
//
// Takes suite (*TypeSuite) which supplies the database, schema, rows, dialect and
// queries.
// Takes visit (func) which receives the connection, zero-based index, SQL, analysed query
// and its diagnostics. A query absent from the report has nil analysis.
func VisitPreparedQueries(t *testing.T, suite *TypeSuite, visit func(*sql.Conn, int, string, *analysis.Query, []string)) {
	t.Helper()

	ctx := t.Context()
	connection, err := suite.Database.Conn(ctx)
	require.NoError(t, err)
	defer func() { _ = connection.Close() }()
	for _, statement := range slices.Concat(suite.Schema, suite.Rows) {
		_, err := connection.ExecContext(ctx, statement)
		require.NoError(t, err, "running the fixture statement %q", statement)
	}
	report, messages := analyseProbes(t, suite)
	queries := make(map[string]*analysis.Query, len(report.Queries))
	for _, query := range report.Queries {
		queries[query.Name] = query
	}
	for index, query := range suite.Queries {
		visit(connection, index, query, queries[probeName(index)], messages[index])
	}
}

// compareParameters fails the test for each placeholder of a probe query whose inferred
// type differs from the engine's and is not allowlisted.
//
// Takes t (*testing.T) which reports a failed check.
// Takes suite (*TypeSuite) which holds the parser, the allowlist and whether widths are
// compared.
// Takes query (string) which is the probe query.
// Takes inferred ([]dialect.SQLType) which holds the placeholders' inferred types.
// Takes reported ([]string) which holds the type names the engine reports for them.
// Takes messages ([]string) which holds the analysis diagnostics for the query.
func compareParameters(t *testing.T, suite *TypeSuite, query string, inferred []dialect.SQLType, reported, messages []string) {
	t.Helper()

	if len(inferred) != len(reported) {
		assert.Failf(t, "the inferred placeholders differ from the server's",
			"%s: inferred %d placeholders, the server reports %d (%s) %v", query, len(inferred), len(reported), strings.Join(reported, ","), messages)
		return
	}
	for position, name := range reported {
		if name == "" {
			continue
		}
		expected, known := suite.Parse(name)
		require.Truef(t, known, "the server reports a type the suite cannot read, %q, for %q", name, query)
		for _, difference := range compareTypes(inferredType{problem: "", sqlType: inferred[position]}, name, expected, suite.Width) {
			key := fmt.Sprintf("%s $%d%s%s", query, position+1, typeAllowlistSeparator, difference)
			if _, allowed := suite.Allowlist[key]; allowed {
				continue
			}
			assert.Fail(t, "the inferred placeholder type differs from the server's: "+key)
		}
	}
}
