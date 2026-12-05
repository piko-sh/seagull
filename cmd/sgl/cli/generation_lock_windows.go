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
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// tryGenerationOutput claims an exclusive named event for the resolved output.
//
// Readers and writers use the same event across sessions. Windows releases the claim when
// the last handle closes.
//
// Takes directory (string) which names the resolved output directory.
//
// Returns func() which releases the lock, or is nil when the caller should retry.
// Returns error when the lock cannot be acquired.
func tryGenerationOutput(directory string, _ bool) (func(), error) {
	identity, err := generationObjectPath(directory)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(`Global\Seagull.Generate.` + generationDigest([]byte(strings.ToLower(identity))))
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateEvent(nil, 0, 0, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if handle != 0 {
			_ = windows.CloseHandle(handle)
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	release := func() { _ = windows.CloseHandle(handle) }
	current, err := generationObjectPath(directory)
	if err != nil || !strings.EqualFold(identity, current) {
		release()
		return nil, err
	}
	return release, nil
}

// generationObjectPath resolves existing aliases and keeps any missing suffix in the lock
// name.
//
// Takes directory (string) which names the resolved output directory.
//
// Returns string which is the NT path used to identify the destination.
// Returns error when the path cannot be resolved.
func generationObjectPath(directory string) (string, error) {
	for parent := directory; ; parent = filepath.Dir(parent) {
		file, err := os.Open(parent)
		if errors.Is(err, fs.ErrNotExist) && parent != filepath.Dir(parent) {
			continue
		}
		if err != nil {
			return "", err
		}
		defer func() { _ = file.Close() }()
		prefix, err := generationNTPath(file)
		if err != nil {
			return "", err
		}
		tail, err := filepath.Rel(parent, directory)
		if err != nil {
			return "", err
		}
		return filepath.Join(prefix, tail), nil
	}
}

// generationNTPath reads the NT path of an open directory.
//
// Takes file (*os.File) which holds the directory handle.
//
// Returns string which is the NT path.
// Returns error when the path is unavailable, including errors.ErrUnsupported on
// unsupported filesystems.
func generationNTPath(file *os.File) (string, error) {
	const volumeNameNT = 2
	var buffer [windows.MAX_PATH]uint16
	path := buffer[:]
	size := uint32(windows.MAX_PATH)
	for {
		length, err := windows.GetFinalPathNameByHandle(windows.Handle(file.Fd()), &path[0], size, volumeNameNT)
		if errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_INVALID_FUNCTION) {
			return "", errors.ErrUnsupported
		}
		if err != nil {
			return "", err
		}
		if length < size {
			return windows.UTF16ToString(path[:length]), nil
		}
		if length == ^uint32(0) {
			return "", fs.ErrInvalid
		}
		size = length + 1
		path = make([]uint16, size)
	}
}
