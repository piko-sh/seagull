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

package externalengine_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/cmd/sgl/cli"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_registry"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/tests/externalengine/minibq"
	"seagull.sh/seagull/tests/externalengine/minibqemit"
)

const configuration = `version: 1

databases:
  - name: analytics
    dialect: minibq
    migrations: db/migrations
    queries: db/queries
    go:
      package: store
      driver: minibq
      out: store
`

func TestTheCLIGeneratesCodeForAnExternalEngineByName(t *testing.T) {
	directory := t.TempDir()
	for name, file := range project() {
		require.NoError(t, os.MkdirAll(filepath.Join(directory, "db", filepath.Dir(name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(directory, "db", name), file.Data, 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(directory, "sgl.yaml"), []byte(configuration), 0o600))

	var output bytes.Buffer
	code := cli.MainContext(t.Context(), []string{"generate"},
		cli.WithDirectory(directory),
		cli.WithIO(nil, &output, &output),
		cli.WithDialect(minibq.Name, func(dialect_registry.Options) (dialect.Dialect, error) { return minibq.New(), nil }),
		cli.WithEmitter(minibq.Name, func(*cli.EmitterRequest) (emit.EmitterPort, error) { return minibqemit.New(), nil }),
	)
	require.Zero(t, code, output.String())

	generated, err := os.ReadFile(filepath.Join(directory, "store", "queries.go"))
	require.NoError(t, err)
	assert.Contains(t, string(generated), "func (queries *Queries) ListUsers(ctx context.Context, id int64) ([]ListUsersRow, error)")
}
