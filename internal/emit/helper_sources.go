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

package emit

import "embed"

// DriverHelperFiles holds the built-in driver helper templates. The vocabulary planner
// and file renderers read the same source files.
//
//go:embed databasesql/internal/source/driver_composites.go
//go:embed databasesql/internal/source/prepared.go
//go:embed databasesql/internal/source/duckdb_appending.go
//go:embed databasesql/internal/source/clickhouse_batches.go
//go:embed pgx/internal/source/null_pgx.go
//go:embed clickhouse/internal/source/native_composites.go
//go:embed internal/chvalues/source/clickhouse_values.go
//go:embed internal/chvalues/source/clickhouse_appending.go
//go:embed internal/chvalues/source/clickhouse_columns.go
//go:embed internal/chvalues/source/clickhouse_documents.go
//go:embed internal/valuereading/source/value_reading.go
var DriverHelperFiles embed.FS
