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

// Package drivername defines valid emitter names for CLI configuration.
package drivername

import "regexp"

const (
	// Pattern describes a go.driver key, including names registered by custom CLIs.
	Pattern = `^[a-z][a-z0-9_./-]{0,63}$`

	// DatabaseSQL selects the database/sql emitter.
	DatabaseSQL = "database/sql"

	// PGX selects the native pgx emitter.
	PGX = "pgx"

	// ClickHouse selects the native ClickHouse emitter.
	ClickHouse = "clickhouse"
)

// name matches the configuration spelling of a driver.
var name = regexp.MustCompile(Pattern)

// Valid reports whether a go.driver value can select an emitter.
//
// Takes value (string) which is its registration name.
//
// Returns bool which is true for a supported spelling.
func Valid(value string) bool { return name.MatchString(value) }
