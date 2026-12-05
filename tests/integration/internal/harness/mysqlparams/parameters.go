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

// Package mysqlparams compares the analyser's placeholders with MySQL's prepare response.
package mysqlparams

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"net"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/analysis"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/tests/integration/internal/harness"
)

const (
	// floatWidth is the single-precision result width.
	floatWidth = 32

	// endOfFields marks the EOF packet after a list of definitions.
	endOfFields = 0xfe

	// packetHeader is the three-byte payload length and the sequence number.
	packetHeader = 4

	// columnTail is the length byte followed by the twelve fixed field-definition bytes.
	columnTail = 13

	// prepareHeaderLength is the size of a successful prepare response before metadata.
	prepareHeaderLength = 12

	// resultCountOffset follows the status and the statement identifier.
	resultCountOffset = 5

	// parameterCountOffset follows the status, statement identifier and result count.
	parameterCountOffset = 7

	// characterSetOffset follows the field layout length byte.
	characterSetOffset = 1

	// binaryCharacterSet identifies a binary string in a field definition.
	binaryCharacterSet = 63

	// fieldTypeOffset follows the length, character set and display width.
	fieldTypeOffset = 7

	// fieldFlagsOffset follows the type.
	fieldFlagsOffset = fieldTypeOffset + 1

	// unsignedFlag identifies a field accepting unsigned integers.
	unsignedFlag = 1 << 5
)

// fieldTypes names field types returned by the suite's prepare probes.
var fieldTypes = map[byte]string{
	0x00: "DECIMAL",
	0x01: "TINYINT",
	0x02: "SMALLINT",
	0x03: "INT",
	0x04: "FLOAT",
	0x05: "DOUBLE",
	0x08: "BIGINT",
	0x09: "MEDIUMINT",
	0x0a: "DATE",
	0x0b: "TIME",
	0x0c: "DATETIME",
	0xf6: "DECIMAL",
	0xfd: "VARCHAR",
	0xfe: "CHAR",
	0x0f: "VARCHAR",
}

// queries exercise parameter and result domains through the SQL analysis facade.
var queries = []string{
	"SELECT abs(?) AS v FROM numbers",
	"SELECT ceil(?) AS v FROM numbers",
	"SELECT round(?) AS v FROM numbers",
	"SELECT round(?, 2) AS v FROM numbers",
	"SELECT round(n, ?) AS v FROM numbers",
	"SELECT truncate(?, 2) AS v FROM numbers",
	"SELECT truncate(n, ?) AS v FROM numbers",
	"SELECT sqrt(?) AS v FROM numbers",
	"SELECT power(?, 2) AS v FROM numbers",
	"SELECT mod(?, i4) AS v FROM numbers",
	"SELECT mod(i4, ?) AS v FROM numbers",
	"SELECT mod(?, n) AS v FROM numbers",
	"SELECT mod(f8, ?) AS v FROM numbers",
	"SELECT i4 + ? AS v FROM numbers",
	"SELECT ? + i4 AS v FROM numbers",
	"SELECT (? + i4) * f8 AS v FROM numbers",
	"SELECT ? + CAST(n AS DECIMAL(12,3)) AS v FROM numbers",
	"SELECT ? / i4 AS v FROM numbers",
	"SELECT ? + ? AS v",
	"SELECT ? + NULL AS v",
	"SELECT mod(?, NULL) AS v",
	"SELECT ? << i4 AS v FROM numbers",
	"SELECT i4 << ? AS v FROM numbers",
	"SELECT CAST(? + ? AS SIGNED) AS v",
	"SELECT u + ? AS v FROM labels",
	"SELECT label + ? AS v FROM labels",
	"SELECT n * ? AS v FROM numbers",
	"SELECT f8 + ? AS v FROM numbers",
	"SELECT GREATEST(i4, ?) AS v FROM numbers",
	"SELECT CAST(? AS SIGNED) AS v",
	"SELECT CAST(? AS UNSIGNED) AS v",
	"SELECT CONVERT(?, UNSIGNED) AS v",
	"SELECT CAST(CAST(? AS DATE) AS UNSIGNED) AS v",
	"SELECT CAST(? + i4 AS DECIMAL(12,3)) AS v FROM numbers",
	"SELECT CAST(? AS DECIMAL(12,3)) AS v",
	"SELECT CAST(? AS DATE) AS v",
	"SELECT CAST(? AS TIME) AS v",
	"SELECT CAST(? AS DATETIME) AS v",
	"SELECT CAST(? AS CHAR) AS v",
	"SELECT i2 FROM numbers WHERE i2 = ?",
	"SELECT i4 FROM numbers WHERE i4 = ?",
	"SELECT i8 FROM numbers WHERE i8 = ?",
	"SELECT f4 FROM numbers WHERE f4 = ?",
	"SELECT f8 FROM numbers WHERE f8 = ?",
	"SELECT n FROM numbers WHERE n = ?",
	"SELECT u FROM labels WHERE u = ?",
	"SELECT label FROM labels WHERE label = ?",
	"SELECT day_value FROM labels WHERE day_value = ?",
	"SELECT label FROM labels WHERE u = ? AND day_value = ?",
	"UPDATE numbers SET n = ? WHERE i8 = ?",
	"INSERT INTO numbers (i2, i4, i8, f4, f8, n) VALUES (?, ?, ?, ?, ?, ?)",
}

// columnDomains records the storage widths of markers bound directly to columns. MySQL
// widens their wire carriers. A marker used in an arithmetic expression must match the
// prepared width itself.
var columnDomains = map[string][]string{
	"SELECT i2 FROM numbers WHERE i2 = ?":                                   {"SMALLINT"},
	"SELECT i4 FROM numbers WHERE i4 = ?":                                   {"INT"},
	"SELECT f4 FROM numbers WHERE f4 = ?":                                   {"FLOAT"},
	"INSERT INTO numbers (i2, i4, i8, f4, f8, n) VALUES (?, ?, ?, ?, ?, ?)": {"SMALLINT", "INT", "BIGINT", "FLOAT", "DOUBLE", "DECIMAL"},
}

// integerNames identifies the field types whose unsigned flag affects the Go domain.
var integerNames = map[string]bool{"TINYINT": true, "SMALLINT": true, "MEDIUMINT": true, "INT": true, "BIGINT": true}

// Check compares comparison and assignment placeholders with a prepared statement on the
// suite's live server. The Go driver consumes the definitions during preparation and only
// exposes the parameter count.
//
// Takes dsn (string) which connects to the suite's disposable server.
// Takes engine (func() dialect.Dialect) which builds the dialect for that server.
func Check(t *testing.T, dsn string, engine func() dialect.Dialect) {
	t.Helper()

	_, isolated := harness.IsolatedDatabase(t, "mysql", dsn)
	cfg, err := mysql.ParseDSN(isolated)
	require.NoError(t, err)
	capture := &prepareReply{reply: nil}
	cfg.DialFunc = capture.dial
	connector, err := mysql.NewConnector(cfg)
	require.NoError(t, err)
	db := sql.OpenDB(connector)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	harness.VisitPreparedQueries(t, &harness.TypeSuite{
		Dialect: engine, Database: db, Probe: nil, Parse: nil,
		Allowlist: harness.TypeAllowlist{}, Schema: append(harness.MySQLNumericSchema(), "CREATE TABLE labels (u BIGINT UNSIGNED, label VARCHAR(23), day_value DATE)"),
		Rows: nil, Queries: queries, Width: false,
	}, func(conn *sql.Conn, _ int, query string, analysed *analysis.Query, messages []string) {
		require.NotNil(t, analysed, "%s: %v", query, messages)
		params, results := capture.types(t, conn, query)
		require.Len(t, analysed.Parameters, len(params), query)
		require.Len(t, analysed.OutputColumns, len(results), query)
		for i, name := range params {
			inferred := analysed.Parameters[i].SQLType
			width := resultType(inferred)
			if domains := columnDomains[query]; domains != nil {
				require.Len(t, domains, len(params), query)
				assert.Equalf(t, domains[i], width, "%s, column domain of parameter %d", query, i+1)
				width = parameterType(inferred)
			}
			assert.Equalf(t, name, width, "%s, parameter %d inferred as %s", query, i+1, inferred.EngineName)
		}
		for i, name := range results {
			inferred := analysed.OutputColumns[i].SQLType
			assert.Equalf(t, name, resultType(inferred), "%s, result %d inferred as %s", query, i+1, inferred.EngineName)
		}
	})
}

// resultType names the storage type of an output column. Projecting a narrow numeric
// column retains its width even where MySQL widens a marker bound to that column.
//
// Takes inferred (dialect.SQLType) which describes the projected value.
//
// Returns string which names the expected field definition.
func resultType(inferred dialect.SQLType) string {
	if inferred.Category == dialect.TypeCategoryInteger {
		if name, ok := integerResultWidths[inferred.Width]; ok {
			if inferred.Unsigned {
				return "UNSIGNED " + name
			}
			return name
		}
	}
	if inferred.Category == dialect.TypeCategoryFloat && inferred.Width == floatWidth {
		return "FLOAT"
	}
	return parameterType(inferred)
}

// integerResultWidths describes the numeric widths in the prepared result definitions.
var integerResultWidths = map[int]string{8: "TINYINT", 16: "SMALLINT", 24: "MEDIUMINT", 32: "INT", 64: "BIGINT"}

// parameterCarriers maps the scalar domains exercised by the numeric and text fixtures.
var parameterCarriers = map[dialect.SQLTypeCategory]string{
	dialect.TypeCategoryInteger: "BIGINT",
	dialect.TypeCategoryFloat:   "DOUBLE",
	dialect.TypeCategoryDecimal: "DECIMAL",
	dialect.TypeCategoryText:    "VARCHAR",
	dialect.TypeCategoryBinary:  "VARBINARY",
}

// temporalCarriers preserves the date and time distinctions in the prepare response.
var temporalCarriers = map[dialect.TemporalKind]string{
	dialect.TemporalKindDate:      "DATE",
	dialect.TemporalKindTime:      "TIME",
	dialect.TemporalKindTimestamp: "DATETIME",
}

// parameterType returns the type MySQL prepares for an inferred SQL domain. A marker
// bound to a numeric column uses BIGINT or DOUBLE even when the stored column is
// narrower. Date, time, timestamp and unsigned integers retain their distinctions.
//
// Takes inferred (dialect.SQLType) which is the analyser's SQL domain for the marker.
//
// Returns string which names the expected parameter definition in the prepare response.
func parameterType(inferred dialect.SQLType) string {
	if inferred.Category == dialect.TypeCategoryInteger && inferred.Unsigned {
		return "UNSIGNED BIGINT"
	}
	if inferred.Category == dialect.TypeCategoryTemporal {
		if name, ok := temporalCarriers[inferred.Temporal]; ok {
			return name
		}
	}
	if name, ok := parameterCarriers[inferred.Category]; ok {
		return name
	}
	return fmt.Sprintf("%s (%s)", inferred.Category, inferred.EngineName)
}

// prepareReply captures a single prepare response on the fixture connection.
type prepareReply struct {
	reply *bytes.Buffer
}

// recordingConn copies the socket reads only while the driver prepares a statement.
type recordingConn struct {
	net.Conn

	capture *prepareReply
}

// dial opens the connection used by the unencrypted local integration fixture.
func (capture *prepareReply) dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := new(net.Dialer).DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return &recordingConn{Conn: conn, capture: capture}, nil
}

// Read reads from the socket, retaining the bytes only while the driver prepares a query.
func (conn *recordingConn) Read(dst []byte) (int, error) {
	n, err := conn.Conn.Read(dst)
	if conn.capture.reply != nil {
		_, _ = conn.capture.reply.Write(dst[:n])
	}
	return n, err
}

// types reads the parameter definitions immediately after the prepare response header.
// Result column definitions follow those for the parameters and have a different meaning.
func (capture *prepareReply) types(t *testing.T, connection *sql.Conn, query string) (parameters, columns []string) {
	t.Helper()

	var reply bytes.Buffer
	capture.reply = &reply
	stmt, err := connection.PrepareContext(t.Context(), query)
	capture.reply = nil
	require.NoError(t, err, query)
	defer func() { _ = stmt.Close() }()
	header := packet(t, &reply)
	require.GreaterOrEqual(t, len(header), prepareHeaderLength)
	require.Zero(t, header[0])
	params := int(binary.LittleEndian.Uint16(header[parameterCountOffset:]))
	results := int(binary.LittleEndian.Uint16(header[resultCountOffset:]))
	require.Positive(t, params, query)
	names := fields(t, &reply, params, query)

	if reply.Len() > packetHeader && reply.Bytes()[packetHeader] == endOfFields {
		packet(t, &reply)
	}
	return names, fields(t, &reply, results, query)
}

// fields reads one list of field definitions without consuming the next list.
func fields(t *testing.T, reply *bytes.Buffer, count int, query string) []string {
	t.Helper()

	names := make([]string, count)
	for i := range names {
		definition := packet(t, reply)
		require.GreaterOrEqual(t, len(definition), columnTail)
		fixed := definition[len(definition)-columnTail:]
		require.EqualValues(t, columnTail-1, fixed[0])
		name, ok := fieldTypes[fixed[fieldTypeOffset]]
		require.Truef(t, ok, "unrecognised MySQL parameter type %#x for %q", fixed[fieldTypeOffset], query)
		if name == "VARCHAR" && binary.LittleEndian.Uint16(fixed[characterSetOffset:]) == binaryCharacterSet {
			name = "VARBINARY"
		}
		if binary.LittleEndian.Uint16(fixed[fieldFlagsOffset:])&unsignedFlag != 0 && integerNames[name] {
			name = "UNSIGNED " + name
		}
		names[i] = name
	}
	return names
}

// packet reads one complete protocol packet from the captured prepare response.
func packet(t *testing.T, reply *bytes.Buffer) []byte {
	t.Helper()

	header := reply.Next(packetHeader)
	require.Len(t, header, packetHeader)

	header[packetHeader-1] = 0
	size := int(binary.LittleEndian.Uint32(header))
	payload := reply.Next(size)
	require.Len(t, payload, size)
	return payload
}
