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

// Package clickhouse parses and types ClickHouse SQL.
//
// Named placeholders use {name:Type}. Nullable(T) supplies the underlying type and a
// separate nullability flag. Table storage clauses retain reconstructed SQL, which can
// differ from the original formatting and quoting.
//
// The migration backend runs without a default lock. Concurrent migrators need external
// coordination.
package clickhouse
