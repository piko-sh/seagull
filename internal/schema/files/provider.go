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

// Package files reads a declared SQL schema from a file or directory.
package files

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/sqlfile"
)

// Source reads the declared SQL files in a filesystem.
type Source struct {
	// filesystem holds the files.
	filesystem fs.FS

	// name is the path of the declared file or directory.
	name string
}

// New creates a reader for a single SQL file or a directory of SQL files.
//
// Takes filesystem (fs.FS) which holds the declared schema.
// Takes name (string) which is the slash-separated path within the filesystem.
//
// Returns *Source which reads the files on each call.
func New(filesystem fs.FS, name string) *Source {
	return &Source{filesystem: filesystem, name: name}
}

// SchemaDescription identifies the schema files in diagnostics.
//
// Returns string which names the source.
func (*Source) SchemaDescription() string { return "the declared SQL schema" }

// ReadDDL reads one SQL file or the SQL files directly in a directory in filename order.
//
// Takes open (schema.OpenFiles) which supplies the run's size and entry limits.
//
// Returns []schema.DDLScript which holds the named scripts in replay order.
// Returns error when the path is invalid, reading fails or a limit is exceeded.
func (source *Source) ReadDDL(ctx context.Context, open schema.OpenFiles) ([]schema.DDLScript, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if source.filesystem == nil || !fs.ValidPath(source.name) {
		return nil, fmt.Errorf("schema path %q needs a filesystem and a valid path: %w", source.name, fault.ErrInvalidConfig)
	}
	info, err := fs.Stat(source.filesystem, source.name)
	if err != nil {
		return nil, fmt.Errorf("reading schema path %q: %w", source.name, err)
	}
	reader := open(source.filesystem)
	names := []string{source.name}
	if info.IsDir() {
		names, err = schemaFiles(ctx, reader, source.name)
		if err != nil {
			return nil, err
		}
	} else if !strings.HasSuffix(source.name, ".sql") {
		return nil, fmt.Errorf("schema path %q must name a .sql file or a directory: %w", source.name, fault.ErrInvalidConfig)
	}
	scripts := make([]schema.DDLScript, 0, len(names))
	for _, name := range names {
		script, err := readScript(ctx, reader, name)
		if err != nil {
			return nil, err
		}
		scripts = append(scripts, script)
	}
	return scripts, nil
}

// schemaFiles lists the immediate SQL files in a directory in lexical order.
//
// Takes reader (sqlfile.FileReader) which enforces the entry limit.
// Takes directory (string) which is the directory path.
//
// Returns []string which holds the filesystem-relative filenames.
// Returns error when the directory cannot be read.
func schemaFiles(ctx context.Context, reader sqlfile.FileReader, directory string) ([]string, error) {
	entries, err := reader.ReadDir(ctx, directory)
	if err != nil {
		return nil, fmt.Errorf("reading schema directory %q: %w", directory, err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, path.Join(directory, entry.Name()))
		}
	}
	return names, nil
}

// readScript reads the declared schema text under the name used for diagnostics.
//
// Takes reader (sqlfile.FileReader) which enforces the per-file and total limits.
// Takes name (string) which is the path of the file.
//
// Returns schema.DDLScript which holds its text without a leading byte order mark.
// Returns error when reading fails.
func readScript(ctx context.Context, reader sqlfile.FileReader, name string) (schema.DDLScript, error) {
	data, err := reader.ReadFile(ctx, name)
	if err != nil {
		return schema.DDLScript{}, fmt.Errorf("reading schema file %q: %w", name, err)
	}
	return schema.DDLScript{Name: name, Text: string(sqlfile.TrimByteOrderMark(data))}, nil
}
