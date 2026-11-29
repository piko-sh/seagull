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

package analysis

import (
	"io"

	"seagull.sh/seagull/internal/sqlanalysis"
)

// Version identifies the experimental analysis JSON document format.
const Version = sqlanalysis.Version

// Database identifies an analysis within a project.
type Database = sqlanalysis.Database

// WriteJSON writes the experimental versioned document containing the selected databases.
//
// Takes writer (io.Writer) which receives indented JSON and a trailing newline.
// Takes databases ([]Database) which lists the SQL products in project order.
//
// Returns error when the product contains a cycle or the output cannot be written.
func WriteJSON(writer io.Writer, databases []Database) error {
	return sqlanalysis.WriteJSON(writer, databases)
}

// JSONSchema describes version 1 of the experimental analysis document.
//
// Returns []byte which holds indented JSON Schema with a trailing newline.
func JSONSchema() []byte { return sqlanalysis.JSONSchema() }
