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

package dialect_engine_mariadb_test

import (
	"testing"

	"seagull.sh/seagull/internal/apitest"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_mariadb"
)

func TestDialectEngineMariadbFacadeAPI(t *testing.T) {
	t.Parallel()

	surface := apitest.Surface{
		"Option": dialect_engine_mariadb.Option(nil),

		"New":                       dialect_engine_mariadb.New,
		"WithName":                  dialect_engine_mariadb.WithName,
		"WithANSIQuotes":            dialect_engine_mariadb.WithANSIQuotes,
		"WithReturning":             dialect_engine_mariadb.WithReturning,
		"WithServerVersion":         dialect_engine_mariadb.WithServerVersion,
		"WithMaxParseDepth":         dialect_engine_mariadb.WithMaxParseDepth,
		"WithMaxTokensPerStatement": dialect_engine_mariadb.WithMaxTokensPerStatement,
	}

	apitest.Check(t, surface, "facade_test.golden.yaml")
}
