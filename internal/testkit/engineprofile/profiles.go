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

package engineprofile

// profiles holds every engine's profile, ordered by name.
var profiles = []Profile{
	{
		Name: ClickHouse, Family: ClickHouse, Local: LocalContainer, Returning: 0,
		Migrations: Migrations{
			DefaultLock: LockNone, TransactionalDDL: false, TransactionalSeeds: false, AppendOnlyHistory: true, MultiStatementSeeds: false,
		},
		UnquotedNamesIgnoreCase: false, ArrayParameters: false, AsyncMutations: true, PlainDDL: false, IndexedColumnsFixed: false,
	},
	{
		Name: CockroachDB, Family: Postgres, Local: LocalContainer, Returning: Insert | Update | Delete,
		Migrations: Migrations{
			DefaultLock: LockTable, TransactionalDDL: false, TransactionalSeeds: true, AppendOnlyHistory: false, MultiStatementSeeds: true,
		},
		UnquotedNamesIgnoreCase: true, ArrayParameters: true, AsyncMutations: false, PlainDDL: true, IndexedColumnsFixed: false,
	},
	{
		Name: DuckDB, Family: DuckDB, Local: LocalInProcess, Returning: Insert | Update | Delete,
		Migrations: Migrations{
			DefaultLock: LockLease, TransactionalDDL: true, TransactionalSeeds: true, AppendOnlyHistory: false, MultiStatementSeeds: true,
		},
		UnquotedNamesIgnoreCase: true, ArrayParameters: false, AsyncMutations: false, PlainDDL: true, IndexedColumnsFixed: true,
	},
	{
		Name: MariaDB, Family: MySQL, Local: LocalContainer, Returning: Insert | Delete,
		Migrations: Migrations{
			DefaultLock: LockAdvisory, TransactionalDDL: false, TransactionalSeeds: true, AppendOnlyHistory: false, MultiStatementSeeds: false,
		},
		UnquotedNamesIgnoreCase: true, ArrayParameters: false, AsyncMutations: false, PlainDDL: true, IndexedColumnsFixed: false,
	},
	{
		Name: MySQL, Family: MySQL, Local: LocalContainer, Returning: 0,
		Migrations: Migrations{
			DefaultLock: LockAdvisory, TransactionalDDL: false, TransactionalSeeds: true, AppendOnlyHistory: false, MultiStatementSeeds: false,
		},
		UnquotedNamesIgnoreCase: true, ArrayParameters: false, AsyncMutations: false, PlainDDL: true, IndexedColumnsFixed: false,
	},
	{
		Name: Postgres, Family: Postgres, Local: LocalContainer, Returning: Insert | Update | Delete,
		Migrations: Migrations{
			DefaultLock: LockAdvisory, TransactionalDDL: true, TransactionalSeeds: true, AppendOnlyHistory: false, MultiStatementSeeds: true,
		},
		UnquotedNamesIgnoreCase: true, ArrayParameters: true, AsyncMutations: false, PlainDDL: true, IndexedColumnsFixed: false,
	},
	{
		Name: SQLite, Family: SQLite, Local: LocalInProcess, Returning: Insert | Update | Delete,
		Migrations: Migrations{
			DefaultLock: LockLease, TransactionalDDL: true, TransactionalSeeds: true, AppendOnlyHistory: false, MultiStatementSeeds: true,
		},
		UnquotedNamesIgnoreCase: true, ArrayParameters: false, AsyncMutations: false, PlainDDL: true, IndexedColumnsFixed: false,
	},
	{
		Name: TimescaleDB, Family: Postgres, Local: LocalContainer, Returning: Insert | Update | Delete,
		Migrations: Migrations{
			DefaultLock: LockAdvisory, TransactionalDDL: true, TransactionalSeeds: true, AppendOnlyHistory: false, MultiStatementSeeds: true,
		},
		UnquotedNamesIgnoreCase: true, ArrayParameters: true, AsyncMutations: false, PlainDDL: true, IndexedColumnsFixed: false,
	},
}
