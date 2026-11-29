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

package postgres

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

func TestDDLClausesAfterTheBodyAreRead(t *testing.T) {
	t.Parallel()

	cockroach := cockroachDBParsing()
	testCases := []struct {
		name    string
		sql     string
		options []Option
	}{
		{name: "a partial index", sql: "CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS i ON ONLY w (id, lower(name) DESC NULLS LAST) INCLUDE (name) NULLS NOT DISTINCT WITH (fillfactor = 70) TABLESPACE fast WHERE name <> ''"},
		{name: "a hash-sharded index on CockroachDB", sql: "CREATE INDEX i ON w (id) USING HASH STORING (name) WHERE id > 0 NOT VISIBLE", options: cockroach},
		{name: "a table's locality on CockroachDB", sql: "CREATE TABLE t (id int) LOCALITY REGIONAL BY ROW AS region", options: cockroach},
		{name: "a sequence's node cache on CockroachDB", sql: "CREATE SEQUENCE s PER NODE CACHE 10", options: cockroach},
		{name: "a view with a check option", sql: "CREATE VIEW v AS SELECT id FROM w WITH CASCADED CHECK OPTION"},
		{name: "a materialised view without data", sql: "CREATE MATERIALIZED VIEW v AS SELECT id FROM w WITH NO DATA"},
		{name: "a table from a query without data", sql: "CREATE TABLE t AS SELECT id FROM w WITH NO DATA"},
		{name: "a partitioned table and its clauses", sql: "CREATE TABLE p (id int, d date) PARTITION BY RANGE (d) USING heap WITH (fillfactor = 70) TABLESPACE fast"},
		{name: "a range partition partitioned again", sql: "CREATE TABLE p1 PARTITION OF w FOR VALUES FROM (1) TO (10) PARTITION BY HASH (id)"},
		{name: "a hash partition", sql: "CREATE TABLE p2 PARTITION OF w FOR VALUES WITH (MODULUS 4, REMAINDER 0)"},
		{name: "a default partition", sql: "CREATE TABLE p3 PARTITION OF w DEFAULT"},
		{name: "a temporary table dropped on commit", sql: "CREATE TEMP TABLE t (a int) ON COMMIT DROP"},
		{name: "a sequence's options", sql: "CREATE SEQUENCE s AS bigint INCREMENT BY -1 MINVALUE -100 NO MAXVALUE START WITH -1 CACHE 10 NO CYCLE OWNED BY w.id"},
		{name: "a sequence restarted", sql: "ALTER SEQUENCE s RESTART WITH 5 OWNER TO admin"},
		{name: "a trigger and its clauses", sql: "CREATE TRIGGER tr AFTER INSERT OR UPDATE OF id, name OR DELETE ON w REFERENCING NEW TABLE AS n OLD TABLE o FOR EACH STATEMENT WHEN (pg_trigger_depth() < 1) EXECUTE PROCEDURE audit('w', 1)"},
		{name: "a constraint trigger", sql: "CREATE CONSTRAINT TRIGGER tr AFTER INSERT ON w FROM other NOT DEFERRABLE FOR EACH ROW EXECUTE FUNCTION app.audit()"},
		{name: "several tables dropped", sql: "DROP TABLE a, b CASCADE"},
		{name: "a trigger dropped with CASCADE", sql: "DROP TRIGGER tr ON w CASCADE"},
		{name: "an index dropped with CASCADE", sql: "DROP INDEX a, b CASCADE"},
		{name: "a range type", sql: "CREATE TYPE r AS RANGE (subtype = float8)"},
		{name: "a type's owner changed", sql: "ALTER TYPE mood OWNER TO admin"},
		{name: "a domain's default set", sql: "ALTER DOMAIN d SET DEFAULT 1"},
		{name: "a schema and its owner", sql: "CREATE SCHEMA s AUTHORIZATION admin"},
		{name: "an extension's options", sql: "CREATE EXTENSION IF NOT EXISTS hstore WITH SCHEMA public VERSION '1.4' CASCADE"},
		{name: "a view's owner changed", sql: "ALTER VIEW v OWNER TO admin"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := applyWithContext(t.Context(), New(testCase.options...), testCase.sql)

			require.NoError(t, err)
		})
	}
}

func TestDDLWordsLeftAfterTheStatementAreRefused(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		sql      string
		wantNear string
	}{
		{name: "a drop with a stray word", sql: "DROP TABLE w bogus", wantNear: "bogus"},
		{name: "an index with a stray word", sql: "CREATE INDEX wi ON w (id) bogus", wantNear: "bogus"},
		{name: "a table with a stray word", sql: "CREATE TABLE t (id int) bogus", wantNear: "bogus"},
		{name: "an ALTER TABLE action no engine has", sql: "ALTER TABLE w bogus", wantNear: "bogus"},
		{name: "a plain view WITH DATA", sql: "CREATE VIEW v AS SELECT 1 WITH DATA", wantNear: "WITH"},
		{name: "a materialised view WITH CHECK OPTION", sql: "CREATE MATERIALIZED VIEW v AS SELECT 1 WITH CHECK OPTION", wantNear: "WITH"},
		{name: "a trigger with a stray word", sql: "CREATE TRIGGER tr BEFORE INSERT ON w FOR EACH ROW EXECUTE FUNCTION f() bogus", wantNear: "bogus"},
		{name: "a sequence with a stray word", sql: "CREATE SEQUENCE s START 1 bogus", wantNear: "bogus"},
		{name: "CockroachDB's LOCALITY on PostgreSQL", sql: "CREATE TABLE t (id int) LOCALITY GLOBAL", wantNear: "LOCALITY"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := applyWithContext(t.Context(), New(), testCase.sql)

			var parseError *dialectkit.ParseError
			require.True(t, errors.As(err, &parseError), "want a parse error, got %v", err)
			assert.Equal(t, testCase.wantNear, parseError.Token)
			assert.Equal(t, "expected the end of the statement", parseError.Message)
		})
	}
}

func cockroachDBParsing() []Option {
	return []Option{
		WithFlavour(Flavour{
			ExpressionIndexElements: true,
			CockroachDBClauses:      true,
			SharedObjectNamespace:   true,
			InlineIndexElements:     true,
		}),
		WithDDLRules(func(rules *dialect.DDLRules) { rules.NotNullConstraintsNamed = false }),
	}
}

func TestRangeCompanionNamesPreserveTheServerIdentifierLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ source, expected string }{
		{"range_range_range", "multirange_range_range"},
		{"Range_rangeRange", "Range_multirangeRange"},
		{"SizeRANGE", "SizeRANGE_multirange"},
		{strings.Repeat("a", 63), strings.Repeat("a", 52) + "_multirange"},
		{strings.Repeat("é", 29) + "range", strings.Repeat("é", 29) + "multi"},
		{strings.Repeat("c", 64) + "range", strings.Repeat("c", 52) + "_multirange"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.expected, defaultMultirangeName(clipIdentifier(tc.source, identifierBytes)))
		})
	}
}
