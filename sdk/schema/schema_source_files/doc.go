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

// Package schema_source_files builds a schema catalogue by replaying declared SQL through
// the generator's dialect.
//
// Pass [New] a filesystem and a slash-separated path to a .sql
// file or directory. A directory contributes its immediate .sql files in lexical filename
// order. An existing empty directory describes an empty schema.
//
// The generator applies its file and directory limits and shares its byte budget with
// query files. A direct BuildCatalogue call applies the default limits.
//
//	engine := dialect_engine_duckdb.New()
//	source := schema_source_files.New(os.DirFS("."), "db/schema", engine)
//	generator, err := seagull.New(engine, seagull.WithSchemaSource(source))
package schema_source_files
