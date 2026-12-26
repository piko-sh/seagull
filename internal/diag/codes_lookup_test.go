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

package diag_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
)

func TestCodesReturnsACopy(t *testing.T) {
	first := diag.Codes()
	first[0].Title = "changed"
	assert.NotEqual(t, "changed", diag.Codes()[0].Title)
}

func TestLookupCode(t *testing.T) {
	testCases := []struct {
		input string
		want  string
		found bool
	}{
		{input: "Q012", want: "Q012", found: true},
		{input: "q012", want: "Q012", found: true},
		{input: "Q12", want: "Q012", found: true},
		{input: "12", want: "Q012", found: true},
		{input: " q1 ", want: "Q001", found: true},
		{input: "Q051", want: "Q051", found: true},
		{input: "q52", want: "Q052", found: true},
		{input: "Q019", found: false},
		{input: "Q021", found: false},
		{input: "Q025", found: false},
		{input: "Q999", found: false},
		{input: "", found: false},
		{input: "Q", found: false},
		{input: "QX12", found: false},
		{input: "-1", found: false},
		{input: "99999999999999999999999", found: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.input, func(t *testing.T) {
			entry, found := diag.LookupCode(testCase.input)
			require.Equal(t, testCase.found, found)
			assert.Equal(t, testCase.want, entry.Code)
		})
	}
}

func TestLookupCodeSeverities(t *testing.T) {
	testCases := map[string]diag.ErrorSeverity{
		diag.CodeUnknownColumn:            diag.SeverityWarning,
		diag.CodeDuplicateQueryName:       diag.SeverityError,
		diag.CodeMultipleStatements:       diag.SeverityError,
		diag.CodeAliasPrefix:              diag.SeverityHint,
		diag.CodeForeignPrefix:            diag.SeverityWarning,
		diag.CodeOptionalNonOneCommand:    diag.SeverityError,
		diag.CodeCompleteNonBatchCommand:  diag.SeverityError,
		diag.CodeReturningNotSupported:    diag.SeverityError,
		diag.CodeUnreferencedParameter:    diag.SeverityError,
		diag.CodeDiagnosticLimit:          diag.SeverityWarning,
		diag.CodeDuplicateObject:          diag.SeverityError,
		diag.CodeUnknownObject:            diag.SeverityError,
		diag.CodePartlyAnalysed:           diag.SeverityWarning,
		diag.CodeRecoveredPanic:           diag.SeverityError,
		diag.CodeViewDerivationUnsettled:  diag.SeverityWarning,
		diag.CodeExternalObjectChanged:    diag.SeverityError,
		diag.CodeExternalDeclarationDrift: diag.SeverityWarning,
	}
	for code, severity := range testCases {
		entry, found := diag.LookupCode(code)
		require.True(t, found, code)
		assert.Equal(t, severity, entry.Severity, code)
	}
}
