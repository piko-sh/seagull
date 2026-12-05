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

package cockroachdb_test

import (
	"testing"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/cockroachdb"
	"seagull.sh/seagull/internal/dialect/dialecttest"
	"seagull.sh/seagull/internal/dialect/postgres"
)

func FuzzGenerate(f *testing.F) {
	dialecttest.FuzzGenerate(f, func() dialect.DialectPort { return cockroachdb.New() }, "testdata")
}

func FuzzStructuredQuery(f *testing.F) {
	dialecttest.FuzzStructuredQuery(f, func() dialect.DialectPort { return cockroachdb.New() })
}

func FuzzGenerateFiles(f *testing.F) {
	dialecttest.FuzzGenerateFiles(f, func() dialect.DialectPort { return cockroachdb.New() }, "testdata")
}

func FuzzLexicalProfile(f *testing.F) {
	dialecttest.FuzzLexicalProfile(f, func() dialect.DialectPort { return cockroachdb.New() }, "testdata")
}

func TestFuzzCorpusAudit(t *testing.T) {
	dialecttest.AuditFuzzCorpus(t, func(serverVersion string) dialect.DialectPort {
		return cockroachdb.New(postgres.Options.WithServerVersion(serverVersion))
	}, "testdata")
}
