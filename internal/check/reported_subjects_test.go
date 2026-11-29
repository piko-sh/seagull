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

package check

import (
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/diag"
)

func TestReportedSubjectsAnswerWhatWasReportedAlready(t *testing.T) {
	t.Parallel()

	reported := newReportedSubjects([]diag.SourceError{
		{Code: diag.CodeUnknownColumn, Message: `unknown column "nmae" in table "users"`, Subject: &diag.Subject{Kind: diag.SubjectColumn, Name: "nmae", Reason: diag.ReasonUnknown}},
		{Code: diag.CodeUnknownFunction, Message: `unknown function "lowr"`, Subject: new(diag.About(diag.SubjectFunction, "lowr"))},
		{Code: diag.CodeEngineReading, Message: `a "quoted" name about no one object`},
	})

	testCases := []struct {
		name    string
		code    string
		subject diag.Subject
		want    bool
	}{
		{name: "a reported column", code: diag.CodeUnknownColumn, subject: diag.About(diag.SubjectColumn, "nmae"), want: true},
		{name: "a table the message quotes", code: diag.CodeUnknownColumn, subject: diag.About(diag.SubjectRelation, "users"), want: false},
		{name: "a column under another code", code: diag.CodeUnknownFunction, subject: diag.About(diag.SubjectColumn, "nmae"), want: false},
		{name: "a reported function", code: diag.CodeUnknownFunction, subject: diag.About(diag.SubjectFunction, "lowr"), want: true},
		{name: "a function named like a column", code: diag.CodeUnknownColumn, subject: diag.About(diag.SubjectFunction, "nmae"), want: false},
		{name: "a name quoted in a message without a subject", code: diag.CodeEngineReading, subject: diag.About(diag.SubjectColumn, "quoted"), want: false},
		{name: "no subject", code: diag.CodeEngineReading, subject: diag.Subject{}, want: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, testCase.want, reported.has(testCase.code, testCase.subject))
		})
	}
}
