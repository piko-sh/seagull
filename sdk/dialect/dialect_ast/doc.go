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

// Package dialect_ast defines the model SQL dialects return to the analyser.
//
// A parser keeps each native node in [ParsedStatement.Raw]. It describes DDL as a
// [SchemaChange] and queries as a [RawQueryAnalysis]. Use the shared [Expression] types
// for query expressions so the analyser can resolve their types.
package dialect_ast
