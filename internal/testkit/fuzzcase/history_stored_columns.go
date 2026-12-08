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

package fuzzcase

import (
	"fmt"
	"math"
	"strings"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

const (
	// storedColumnsByte follows the previous row payload and stored-view choice.
	storedColumnsByte = scenarioValueByte + maxRows + 1

	// storedColumnsMarker reserves this extended history envelope.
	storedColumnsMarker = 0xa9
)

// StoredColumnsHistory compares an engine-resolved input, a view and a materialised copy.
type StoredColumnsHistory struct {
	// Column is a bounded, unquoted SQL identifier selected by the independent model.
	Column string

	// Value is the signed test value in the source row.
	Value int64

	// File reports that the source is an automatically typed local CSV file.
	File bool

	// Modelled reports that Seagull reads the source's columns, as it does for MySQL's
	// CREATE TABLE ... AS TABLE, so they flow through the view and the copy by name.
	Modelled bool
}

// storedColumnSeeds adds distinct named, positive and negative source rows without
// changing the decoding of previous short layout versions.
//
// Takes engine (string) which is the engine profile name.
//
// Returns [][]byte which holds the seed inputs, or nil for engines other than DuckDB and
// MySQL.
func storedColumnSeeds(engine string) [][]byte {
	if engine != engineprofile.DuckDB && engine != engineprofile.MySQL {
		return nil
	}
	const negativeRow, positiveRow = 7, 215
	var result [][]byte
	for _, value := range []byte{negativeRow, positiveRow} {
		data := make([]byte, storedColumnsByte+1)
		data[0], data[1], data[scenarioValueByte], data[storedColumnsByte] = HistoryVersion, historyViewLifecycle, value, storedColumnsMarker
		result = append(result, data)
	}
	return result
}

// storedColumnHistory selects only the two engines with independently known source forms.
//
// Takes engine (string) which is the engine profile name.
// Takes data ([]byte) which is the fuzz input.
//
// Returns *StoredColumnsHistory which is the decoded history, or nil when the engine or
// input does not select one.
func storedColumnHistory(engine string, data []byte) *StoredColumnsHistory {
	if engine != engineprofile.DuckDB && engine != engineprofile.MySQL {
		return nil
	}
	if len(data) <= storedColumnsByte || data[storedColumnsByte] != storedColumnsMarker || data[1]%historyCount != historyViewLifecycle {
		return nil
	}
	choice := data[scenarioValueByte]
	columns := [...]string{"weight", "pieces", "depth"}
	return &StoredColumnsHistory{
		Column: columns[int(choice)%len(columns)], Value: int64(choice) + math.MinInt8, File: engine == engineprofile.DuckDB,
		Modelled: engine == engineprofile.MySQL,
	}
}

// Statements builds the same stored relations for the native and static observations.
//
// Takes path (string) which locates the native DuckDB input file.
//
// Returns []string which contains the migrations in execution order.
func (h *StoredColumnsHistory) Statements(path string) []string {
	steps := []string{
		"CREATE VIEW fuzz_stored_columns AS SELECT * FROM fuzz_runtime_input",
		"CREATE TABLE fuzz_copied_columns AS SELECT * FROM fuzz_stored_columns",
		"CREATE VIEW fuzz_explicit_columns AS SELECT 11 AS fixed_value FROM fuzz_copied_columns",
	}
	if h.File {
		reader := "CREATE VIEW fuzz_runtime_input AS SELECT * FROM read_csv('" + strings.ReplaceAll(path, "'", "''") + "')"
		return append([]string{reader}, steps...)
	}
	return append([]string{
		"CREATE TABLE fuzz_declared_input (" + h.Column + " BIGINT NOT NULL, marker BIGINT NOT NULL)",
		fmt.Sprintf("INSERT INTO fuzz_declared_input VALUES (%d, 7)", h.Value),
		"CREATE TABLE fuzz_runtime_input AS TABLE fuzz_declared_input",
	}, steps...)
}

// schemaHistory also gives the offline structured generator a positive query reached both
// directly and through the alternative sequence containing the unknown columns.
//
// Takes engine (string) which is the engine profile name.
// Takes data ([]byte) which is the fuzz input, copied into the direct scenario.
//
// Returns SchemaHistory which holds the direct scenario and the stored-column steps.
func (h *StoredColumnsHistory) schemaHistory(engine string, data []byte) SchemaHistory {
	const feature = "stored-runtime-columns"
	query := scenarioQuery("FromKnown", "SELECT fixed_value FROM fuzz_explicit_columns", nil, nil, 1, true)
	direct := Scenario{
		Engine: engine, Data: append([]byte(nil), data...), Schema: []string{"CREATE VIEW fuzz_explicit_columns AS SELECT 11 AS fixed_value"},
		Inserts: nil, Queries: []ScenarioQuery{query}, Relations: nil, Features: []string{"history/" + feature},
	}
	statements := h.Statements("local-column-source.csv")
	return SchemaHistory{StoredColumns: h, Direct: direct, Feature: feature, Initial: statements[:1], Inserts: nil, Steps: statements[1:]}
}
