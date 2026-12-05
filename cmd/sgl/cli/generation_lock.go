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

package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// generationLockPoll sets the delay between lock attempts.
const generationLockPoll = 10 * time.Millisecond

// canonicalOutput resolves symlinks in the existing portion of an output path.
//
// Takes output (string) which names the configured output directory.
//
// Returns string which is the absolute path, including any missing suffix.
// Returns error when the path cannot be resolved or contains a dangling symlink.
func canonicalOutput(output string) (string, error) {
	full, err := filepath.Abs(output)
	if err != nil {
		return "", err
	}
	current := full
	for {
		actual, err := filepath.EvalSymlinks(current)
		if err == nil {
			tail, relErr := filepath.Rel(current, full)
			if relErr != nil {
				return "", relErr
			}
			return filepath.Join(actual, tail), nil
		}
		if entry, statErr := os.Lstat(current); statErr == nil && entry.Mode()&os.ModeSymlink != 0 {
			return "", err
		}
		parent := filepath.Dir(current)
		if !errors.Is(err, fs.ErrNotExist) || parent == current {
			return "", err
		}
		current = parent
	}
}

// generationOutput holds the resolved destination and its process coordination resource.
type generationOutput struct {
	// release drops the locks held for the output directory.
	release func()

	// directory names the resolved destination covered by the lock.
	directory string
}

// lockGenerationOutput waits for a lock on the current target of the configured path.
//
// Takes output (string) which names the configured output directory.
// Takes writes (bool) which requests exclusive access for a write.
//
// Returns *generationOutput which holds the resolved directory and its release function.
// Returns error when the path or lock is unavailable or the wait is cancelled.
func lockGenerationOutput(ctx context.Context, output string, writes bool) (*generationOutput, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		lock, err := tryConfiguredOutput(output, writes)
		if lock != nil || err != nil {
			return lock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(generationLockPoll):
		}
	}
}

// tryConfiguredOutput attempts to lock the destination and checks that the path still
// points there.
//
// Takes output (string) which names the configured output directory.
// Takes writes (bool) which requests exclusive access for a write.
//
// Returns *generationOutput which holds the lock, or is nil on contention or a change of
// target.
// Returns error when the lock cannot be acquired or the path cannot be resolved.
func tryConfiguredOutput(output string, writes bool) (*generationOutput, error) {
	directory, err := canonicalOutput(output)
	if err != nil {
		return nil, err
	}
	release, err := tryGenerationOutput(directory, writes)
	if release == nil || err != nil {
		return nil, err
	}
	current, err := canonicalOutput(output)
	if err == nil && current == directory {
		return &generationOutput{directory: directory, release: release}, nil
	}
	release()
	return nil, err
}
