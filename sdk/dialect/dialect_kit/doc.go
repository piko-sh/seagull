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

// Package dialect_kit provides interfaces and tools for implementing a SQL dialect.
//
// Implement [DialectPort] and pass it to [Wrap] to use it with the generator or analyser.
// A dialect can implement optional ports such as [FunctionResolverPort] to supply
// engine-specific rules. Its parser returns values from sdk/dialect/dialect_ast.
//
// [ScanTokens] and [NewScanner] read SQL tokens using the dialect's [Rules].
// [LexStatements] and [Cursor] support handwritten parsers. [Promote] and
// [CatalogueBuilder] help define the engine's type and function rules.
package dialect_kit
