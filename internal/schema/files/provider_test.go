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

package files_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/schema"
	"seagull.sh/seagull/internal/schema/files"
	"seagull.sh/seagull/internal/sqlfile"
)

func TestReadDDLReadsADirectoryInFilenameOrderSkippingSpecialFiles(t *testing.T) {
	t.Parallel()

	filesystem := fstest.MapFS{
		"schema/02_orders.sql": {Data: []byte("CREATE TABLE orders (id int);")},
		"schema/01_users.sql":  {Data: []byte("\xef\xbb\xbfCREATE TABLE users (id int);")},
		"schema/pipe.sql":      {Mode: fs.ModeNamedPipe},
		"schema/notes.md":      {Data: []byte("ignored")},
		"schema/nested/x.sql":  {Data: []byte("CREATE TABLE ignored (id int);")},
	}
	scripts, err := files.New(filesystem, "schema").ReadDDL(t.Context(), limitedOpener())
	require.NoError(t, err)
	assert.Equal(t, []schema.DDLScript{
		{Name: "schema/01_users.sql", Text: "CREATE TABLE users (id int);"},
		{Name: "schema/02_orders.sql", Text: "CREATE TABLE orders (id int);"},
	}, scripts)
}

func TestReadDDLReadsOneFile(t *testing.T) {
	t.Parallel()

	filesystem := fstest.MapFS{"schema.sql": {Data: []byte("CREATE TABLE users (id int);")}}
	scripts, err := files.New(filesystem, "schema.sql").ReadDDL(t.Context(), limitedOpener())
	require.NoError(t, err)
	assert.Equal(t, []schema.DDLScript{{Name: "schema.sql", Text: "CREATE TABLE users (id int);"}}, scripts)
}

func TestReadDDLRefusesInvalidSources(t *testing.T) {
	t.Parallel()

	filesystem := fstest.MapFS{"schema.txt": {Data: []byte("CREATE TABLE users (id int);")}}
	testCases := []struct {
		name       string
		filesystem fs.FS
		target     string
		wantErr    error
	}{
		{name: "no filesystem", filesystem: nil, target: "schema.sql", wantErr: fault.ErrInvalidConfig},
		{name: "invalid path", filesystem: filesystem, target: "../schema.sql", wantErr: fault.ErrInvalidConfig},
		{name: "not a sql file", filesystem: filesystem, target: "schema.txt", wantErr: fault.ErrInvalidConfig},
		{name: "missing path", filesystem: filesystem, target: "missing.sql", wantErr: fs.ErrNotExist},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := files.New(testCase.filesystem, testCase.target).ReadDDL(t.Context(), limitedOpener())
			require.Error(t, err)
			assert.True(t, errors.Is(err, testCase.wantErr), "%v", err)
		})
	}
}

func TestReadDDLEnforcesTheFileSizeLimit(t *testing.T) {
	t.Parallel()

	filesystem := fstest.MapFS{"schema.sql": {Data: []byte("CREATE TABLE users (id int);")}}
	open := func(filesystem fs.FS) sqlfile.FileReader { return sqlfile.NewFSReader(filesystem, 4, 10) }
	_, err := files.New(filesystem, "schema.sql").ReadDDL(t.Context(), open)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "schema.sql")
}

func limitedOpener() schema.OpenFiles {
	return func(filesystem fs.FS) sqlfile.FileReader { return sqlfile.NewFSReader(filesystem, 1<<20, 100) }
}
