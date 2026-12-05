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

package sqlexec

import (
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/clickhouse"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/cockroachdb"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/duckdb"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/mysql"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/postgres"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/sqlite"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/timescaledb"
)

func Postgres(options ...BackendOption) Backend { return Builtin(postgres.Spec, options...) }

func PostgresPgBouncer(options ...BackendOption) Backend {
	return Builtin(postgres.PgBouncerSpec, options...)
}

func CockroachDB(options ...BackendOption) Backend { return Builtin(cockroachdb.Spec, options...) }

func TimescaleDB(options ...BackendOption) Backend { return Builtin(timescaledb.Spec, options...) }

func MySQL(options ...BackendOption) Backend { return Builtin(mysql.Spec, options...) }

func SQLite(options ...BackendOption) Backend { return Builtin(sqlite.Spec, options...) }

func ClickHouse(options ...BackendOption) Backend { return Builtin(clickhouse.Spec, options...) }

func DuckDB(options ...BackendOption) Backend { return Builtin(duckdb.Spec, options...) }
