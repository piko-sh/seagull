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

// Package cockroachdb supplies the CockroachDB migration provider.
package cockroachdb

import (
	"seagull.sh/seagull/internal/migrate/sqlexec/backendspec"
	"seagull.sh/seagull/internal/migrate/sqlexec/providers/postgres"
)

// Spec describes the migration runtime for this PostgreSQL flavour.
//
// Returns backendspec.BackendSpec containing its session, transaction and lock policies.
func Spec() backendspec.BackendSpec {
	spec := postgres.Spec()
	spec.Name = "CockroachDB"
	spec.LockProtocols = []backendspec.LockProtocol{backendspec.CockroachDBTable}
	spec.DefaultLock = backendspec.LockTable
	spec.TransactionalDDL = false
	return spec
}
