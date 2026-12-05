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

package helpergen

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// outputPermissions is the mode of a written template.
const outputPermissions = 0o600

// errStale reports generated templates that differ from what the builders generate.
var errStale = errors.New("generated helper templates are out of date; run make generate-all")

// Templates returns every generated helper template.
//
// Returns []Template which lists them.
func Templates() []Template {
	return templates
}

// Generate writes every helper template under a repository root, or, when validating,
// reports the templates whose files differ from what the builders generate.
//
// Takes root (string) which is the repository root.
// Takes validate (bool) which checks the files instead of writing them.
//
// Returns error when a template cannot be rendered, read or written, or when validating
// finds a stale file.
func Generate(root string, validate bool) error {
	repository, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("opening %s: %w", root, err)
	}
	defer func() { _ = repository.Close() }()
	var stale []error
	for _, template := range templates {
		rendered, err := template.Render()
		if err != nil {
			return err
		}
		path := filepath.FromSlash(template.Path)
		if validate {
			current, err := repository.ReadFile(path)
			if err != nil || !bytes.Equal(current, rendered) {
				stale = append(stale, fmt.Errorf("%s: %w", template.Path, errStale))
			}
			continue
		}
		if err := repository.WriteFile(path, rendered, outputPermissions); err != nil {
			return fmt.Errorf("writing %s: %w", template.Path, err)
		}
	}
	return errors.Join(stale...)
}
