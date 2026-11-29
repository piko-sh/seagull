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
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/sdk/analysis"
)

func TestDocumentRejectsCyclesAndSurfacesWriteErrors(t *testing.T) {
	t.Parallel()
	cyclic := &analysis.SQLType{EngineName: "recursive"}
	cyclic.ElementType = cyclic
	p := &analysis.Analysis{Queries: []*analysis.Query{{OutputColumns: []analysis.OutputColumn{{SQLType: *cyclic}}}}}
	require.ErrorContains(t, analysis.WriteJSON(new(bytes.Buffer), []analysis.Database{{Analysis: p}}), "cyclic analysis")
	require.ErrorIs(t, analysis.WriteJSON(failingWriter{}, nil), errWriting)
}

var errWriting = errors.New("output unavailable")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWriting }

func TestDocumentOmitsAnUnspecifiedDiagnosticOriginAndRefusesUnknownValues(t *testing.T) {
	t.Parallel()

	product := &analysis.Analysis{Diagnostics: []analysis.SourceError{{Message: "a configuration finding"}}}
	var encoded bytes.Buffer
	databases := []analysis.Database{{Analysis: product}}
	require.NoError(t, analysis.WriteJSON(&encoded, databases))
	require.NotContains(t, encoded.String(), `"origin"`)
	product.Diagnostics[0].Origin = analysis.SourceOrigin(255)
	require.ErrorContains(t, analysis.WriteJSON(&encoded, databases), "unknown diagnostic origin")
}
