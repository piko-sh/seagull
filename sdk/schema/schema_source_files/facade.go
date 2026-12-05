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

package schema_source_files

import (
	"io/fs"

	"seagull.sh/seagull/internal/catalogue"
	internaldialect "seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/schema/files"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/schema"
)

// New creates a schema source that replays declared SQL.
//
// A directory contributes its immediate .sql files in lexical filename order. An empty
// directory yields an empty schema.
//
// Takes filesystem (fs.FS) which holds the declared SQL.
// Takes path (string) which names a .sql file or directory in the filesystem.
// Takes engine (dialect.Dialect) which supplies the dialect used by the generator.
//
// Returns schema.SchemaSourcePort which reads the files on each catalogue build.
func New(filesystem fs.FS, path string, engine dialect.Dialect) schema.SchemaSourcePort {
	return catalogue.NewDDLSource(internaldialect.Unwrap(engine), files.New(filesystem, path))
}
