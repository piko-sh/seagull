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

package schema

import (
	"context"
	"io/fs"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/sqlfile"
	"seagull.sh/seagull/internal/sqlmodel"
)

// SchemaSourcePort builds the schema catalogue from somewhere other than the migration
// files. schema_source_postgres and schema_source_sqlite read it from a live database.
//
// A view the source cannot type precisely may carry its definition, the SELECT text, in
// sqlmodel.View.Definition, which the generator analyses to type the view's columns.
//
// The source keeps ownership of the catalogue it returns. The generator copies it before
// adding custom functions and column type overrides and never changes the original, so a
// source may cache one catalogue and return it from every call, and concurrent runs, of
// one generator or of several, may share it. The source must not change a catalogue it
// has returned while a run may still be reading it.
type SchemaSourcePort interface {
	// BuildCatalogue builds the schema catalogue.
	//
	// Returns *sqlmodel.Catalogue which holds the schema. The source keeps ownership, and
	// the generator works on a copy.
	// Returns []diag.SourceError which holds any diagnostics found while building it.
	// Returns error when the catalogue cannot be built.
	BuildCatalogue(ctx context.Context) (*sqlmodel.Catalogue, []diag.SourceError, error)
}

// DDLScript is DDL text a source states its schema in, under the name its diagnostics
// give it.
type DDLScript struct {
	// Name names the script in diagnostics, as a migration's filename does.
	Name string

	// Text holds the script's statements.
	Text string
}

// OpenFiles opens a filesystem with the current run's file limits and byte budget.
type OpenFiles func(fs.FS) sqlfile.FileReader

// DDLReaderPort reads a schema stated as DDL texts, such as the CREATE statements a live
// SQLite database keeps in sqlite_master.
type DDLReaderPort interface {
	// ReadDDL reads the DDL.
	//
	// Takes open (OpenFiles) which supplies the bounded reader for a filesystem source.
	//
	// Returns []DDLScript which holds the scripts in the order they apply.
	// Returns error when the DDL cannot be read.
	ReadDDL(ctx context.Context, open OpenFiles) ([]DDLScript, error)

	// SchemaDescription names this source in diagnostics about missing schema objects.
	//
	// Returns string which identifies the source.
	SchemaDescription() string
}

// DDLFilesPort creates a reader for one SQL file or a directory's immediate .sql files.
//
// The opener and any readers it shares must support concurrent runs.
//
// Takes filesystem (fs.FS) which holds the files.
// Takes path (string) which names the file or directory within filesystem using slashes.
//
// Returns DDLReaderPort which must be non-nil and reads the files on a ReadDDL call.
type DDLFilesPort func(filesystem fs.FS, path string) DDLReaderPort

// DDLSourcePort supplies schema DDL for replay with the generator's dialect, custom
// functions and type overrides.
type DDLSourcePort interface {
	SchemaSourcePort

	DDLReaderPort
}
