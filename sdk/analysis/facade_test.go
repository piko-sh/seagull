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

package analysis_test

import (
	"testing"

	"seagull.sh/seagull/internal/apitest"
	"seagull.sh/seagull/sdk/analysis"
)

func TestAnalysisFacadeAPI(t *testing.T) {
	surface := apitest.Surface{
		"Database":                analysis.Database{},
		"Version":                 analysis.Version,
		"JSONSchema":              analysis.JSONSchema,
		"WriteJSON":               analysis.WriteJSON,
		"ColumnOrigin":            analysis.ColumnOrigin{},
		"Analysis":                analysis.Analysis{},
		"Query":                   analysis.Query{},
		"Placeholder":             analysis.Placeholder{},
		"QueryParameter":          analysis.QueryParameter{},
		"OutputColumn":            analysis.OutputColumn{},
		"Span":                    analysis.Span{},
		"NullabilityOverride":     analysis.NullabilityOverride{},
		"RowShape":                analysis.RowShape{},
		"Catalogue":               analysis.Catalogue{},
		"SQLType":                 analysis.SQLType{},
		"SourceOrigin":            analysis.SourceOrigin(0),
		"OriginUnspecified":       analysis.OriginUnspecified,
		"OriginMigration":         analysis.OriginMigration,
		"OriginQuery":             analysis.OriginQuery,
		"OriginSchema":            analysis.OriginSchema,
		"SourceError":             analysis.SourceError{},
		"ResultShape":             analysis.ResultShape{},
		"AllowedColumn":           analysis.AllowedColumn{},
		"QueryCommand":            analysis.QueryCommand(0),
		"RowQuantifier":           analysis.RowQuantifier(0),
		"QueryCommandOne":         analysis.QueryCommandOne,
		"RowQuantifierNone":       analysis.RowQuantifierNone,
		"RowQuantifierAll":        analysis.RowQuantifierAll,
		"RowQuantifierDistinct":   analysis.RowQuantifierDistinct,
		"RowQuantifierDistinctOn": analysis.RowQuantifierDistinctOn,
		"QueryCommandMany":        analysis.QueryCommandMany,
		"QueryCommandExec":        analysis.QueryCommandExec,
		"QueryCommandExecResult":  analysis.QueryCommandExecResult,
		"QueryCommandExecRows":    analysis.QueryCommandExecRows,
		"QueryCommandBatch":       analysis.QueryCommandBatch,
		"QueryCommandStream":      analysis.QueryCommandStream,
		"QueryCommandCopyFrom":    analysis.QueryCommandCopyFrom,
		"QueryCommandAsyncExec":   analysis.QueryCommandAsyncExec,
	}
	apitest.Check(t, surface, "facade_test.golden.yaml")
}
