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

package fuzztyped

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/internal/testkit/fuzzbuilder"
	"seagull.sh/seagull/internal/testkit/fuzzcase"
)

var engines = []string{engineprofile.Postgres, engineprofile.TimescaleDB, engineprofile.CockroachDB, engineprofile.MySQL, engineprofile.MariaDB, engineprofile.SQLite, engineprofile.DuckDB, engineprofile.ClickHouse}

func TestDecodersKeepTheirVersions(t *testing.T) {
	t.Parallel()
	for _, engine := range engines {
		data := []byte{Version, 0, 0, 5, 1, 2, 3, 4, 5, 6, 7, 8}
		_, ok := fuzzcase.DecodeScenario(engine, data)
		assert.False(t, ok, "%s: scenario decoder claimed version 15", engine)
		_, ok = fuzzcase.DecodeRuntime(engine, data)
		assert.False(t, ok, "%s: runtime decoder claimed version 15", engine)
		_, ok = fuzzbuilder.Decode(engine, data)
		assert.False(t, ok, "%s: builder decoder claimed version 15", engine)
		_, ok = Decode(engine, []byte{fuzzbuilder.Version})
		assert.False(t, ok, "%s: typed decoder claimed version 16", engine)
	}
}

func TestSeedsReachEveryFamilyAndQuery(t *testing.T) {
	t.Parallel()
	for _, engine := range engines {
		methods := make(map[string]bool)
		for _, seed := range Seeds(engine) {
			model, ok := Decode(engine, seed)
			require.True(t, ok, "%s: seed %v does not decode", engine, seed)
			require.NotEmpty(t, model.String())
			for _, call := range model.Calls {
				methods[call.Method] = true
			}
		}
		assert.Len(t, methods, QueryCount(engine), "%s: seeds call too few methods", engine)
	}
}

func TestClickHouseFloat32WordUsesAllFourInputBytes(t *testing.T) {
	t.Parallel()
	checkFloat32WordSeeds(t, engineprofile.ClickHouse)
}

func TestDuckDBFloat32WordUsesAllFourInputBytes(t *testing.T) {
	t.Parallel()
	checkFloat32WordSeeds(t, engineprofile.DuckDB)
}

func checkFloat32WordSeeds(t *testing.T, engine string) {
	t.Helper()
	reached := map[Mode][]uint32{}
	for _, seed := range Seeds(engine) {
		model, ok := Decode(engine, seed)
		require.True(t, ok)
		call := model.Calls[len(model.Calls)-1]
		if call.Method != "ReadFloat32Word" {
			continue
		}
		start := len(seed) - float32WordBytes
		word := binary.BigEndian.Uint32(seed[start:])
		require.Equal(t, Integer(int64(word)), call.Want[0][0])
		require.Equal(t, Scalar(KindFloat32Word, call.Want[0][0].Text), call.Arguments[0])
		reached[model.Mode] = append(reached[model.Mode], word)

		const differentWord = 0x01234567
		changed := binary.BigEndian.AppendUint32(seed[:start:start], differentWord)
		other, ok := Decode(engine, changed)
		require.True(t, ok)
		require.Equal(t, Integer(differentWord), other.Calls[len(other.Calls)-1].Want[0][0])
	}
	modes := []Mode{ModeDatabaseSQL, ModeNative}
	if engine == engineprofile.DuckDB {
		modes = []Mode{ModeDatabaseSQL, ModePrepared}
	}
	for _, mode := range modes {
		for _, word := range []uint32{0x7f800001, 0x7fa12345, 0xff800123} {
			require.Contains(t, reached[mode], word)
		}
	}
}

func TestEngineRulesRefuseWhatEnginesRefuse(t *testing.T) {
	t.Parallel()
	_, ok := storedFloat(engineprofile.MySQL, Float(math.NaN()))
	assert.False(t, ok, "MySQL stored NaN")
	value, _ := storedFloat(engineprofile.SQLite, Float(math.NaN()))
	assert.Equal(t, KindNull, value.Kind, "SQLite NaN is not NULL")
	value, _ = storedWall(engineprofile.Postgres, wall("1969-12-31T23:59:59.9999995"))
	assert.Equal(t, "1969-12-31T23:59:59.999999", value.Text, "pre-1970 floor")
	_, ok = storedInstant(engineprofile.MySQL, instant("1969-12-31T23:59:59Z"))
	assert.False(t, ok, "MySQL TIMESTAMP stored 1969")
	value, _ = storedInstant(engineprofile.ClickHouse, instant("2024-01-01T00:30:00.123456789+14:00"))
	assert.Equal(t, "2023-12-31T10:30:00.123456789Z", value.Text)
	_, ok = storedArray(engineprofile.Postgres, List(List(Integer(1)), List(Integer(2), Integer(3))))
	assert.False(t, ok, "PostgreSQL stored a jagged array")
	assert.True(t, equalFloat(engineprofile.Postgres, Float(math.NaN()), Float(math.NaN())))
	assert.False(t, equalFloat(engineprofile.ClickHouse, Float(math.NaN()), Float(math.NaN())))
	assert.True(t, equalFloat(engineprofile.DuckDB, Float(math.Copysign(0, -1)), Float(0)), "negative zero does not equal zero")
}

func TestValueEqualityIsExactAndKindChecked(t *testing.T) {
	t.Parallel()
	assert.False(t, Float(0).Equal(Float(math.Copysign(0, -1))), "zero equals negative zero")
	assert.False(t, Integer(1).Equal(Text("1")), "kinds compare equal")
	assert.False(t, List().Equal(Null()), "kinds compare equal")
	assert.True(t, Scalar(KindDecimal, "1.50").Equal(Scalar(KindDecimal, "1.5")), "decimals with trailing zeros differ")
}

func TestValueDescriptionsCutLongTextAtACharacter(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", textDescriptionBound+1)
	described := Text(long).String()
	assert.Contains(t, described, strings.Repeat("é", textDescriptionBound))
	assert.Contains(t, described, "41 characters")
	assert.Equal(t, `"é"`, Text("é").String())
}

func TestExpressionModel(t *testing.T) {
	t.Parallel()
	assert.True(t, like(engineprofile.SQLite, "AbC", "a%"))
	assert.False(t, like(engineprofile.Postgres, "AbC", "a%"))
	assert.True(t, like(engineprofile.MySQL, "é", "_"))
	assert.Equal(t, "Éa", changeCase(engineprofile.ClickHouse, "Éa", unicode.ToLower))
	assert.Equal(t, "éa", changeCase(engineprofile.Postgres, "ÉA", unicode.ToLower))
	planted := Case{Engine: engineprofile.Postgres, Family: expressionFamily, Data: nil, Inserts: nil, Mode: ModeDatabaseSQL,
		Calls: []Call{{Method: "ExprRead", Arguments: nil, Names: nil, Shapes: nil, Want: [][]Value{{Integer(1), Boolean(true)}}, Exec: false}}}
	assert.NotEmpty(t, planted.Problems([]Observation{{Error: "", Rows: [][]Value{{Integer(1), Integer(1)}}}}), "an integer passed as a PostgreSQL boolean")
	planted.Engine = engineprofile.MySQL
	assert.Empty(t, planted.Problems([]Observation{{Error: "", Rows: [][]Value{{Integer(1), Integer(1)}}}}), "a MySQL integer truth value failed")
}

func TestExpressionFunctionsComeFromTheSpecs(t *testing.T) {
	t.Parallel()
	specs := map[string]string{engineprofile.Postgres: "postgres", engineprofile.TimescaleDB: "postgres", engineprofile.CockroachDB: "postgres", engineprofile.MySQL: "mysql",
		engineprofile.MariaDB: "mysql", engineprofile.SQLite: "sqlite", engineprofile.DuckDB: "duckdb", engineprofile.ClickHouse: "clickhouse"}
	for engine, directory := range specs {
		content, err := os.ReadFile(filepath.Join("..", "..", "dialect", directory, "builtin_functions.spec"))
		require.NoError(t, err)
		queries := Queries(engine)
		for _, function := range []string{"lower", "upper", "replace", "abs", "char_length", "length", "lengthUTF8", "nullif", "concat"} {
			if !strings.Contains(queries, function+"(") || strings.Contains(queries, "_"+function+"(") {
				continue
			}
			spelled := map[string]string{"replace": "replaceAll"}[function]
			if engine != engineprofile.ClickHouse || spelled == "" {
				spelled = function
			}
			assert.Regexp(t, regexp.MustCompile(`(?im)^`+spelled+`\(`), string(content), "%s calls %s, which its spec lacks", engine, function)
		}
	}
}
