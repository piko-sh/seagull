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

//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"
)

// tryGenerationOutput locks the ancestors and deepest accessible directory of the output
// path.
//
// Readers and writers both lock the last readable parent exclusively when a directory
// denies read access.
//
// Takes directory (string) which names the resolved output directory.
// Takes writes (bool) which requests exclusive access for a write.
//
// Returns func() which releases the lock, or is nil when the caller should retry.
// Returns error when the lock cannot be acquired.
func tryGenerationOutput(directory string, writes bool) (func(), error) {
	var paths []string
	for path := directory; ; path = filepath.Dir(path) {
		paths = append(paths, path)
		if filepath.Dir(path) == path {
			break
		}
	}
	slices.Reverse(paths)
	handles, boundary := openGenerationDirectories(paths)
	if len(handles) == 0 {
		return nil, boundary
	}
	release := func() {
		for _, f := range handles {
			_ = f.Close()
		}
	}
	acquired, err := lockGenerationDirectories(handles, writes || errors.Is(boundary, fs.ErrPermission))
	if acquired && err == nil {
		acquired, err = unchangedGenerationDirectory(handles, paths, errors.Is(boundary, fs.ErrNotExist))
	}
	if !acquired || err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// lockGenerationDirectories tries to lock open directories from root to leaf.
//
// Takes handles ([]*os.File) which lists the open directories in path order.
// Takes writes (bool) which requests an exclusive lock on the last directory.
//
// Returns bool which reports whether every lock was acquired.
// Returns error when locking fails, or errors.ErrUnsupported if locks are unavailable.
func lockGenerationDirectories(handles []*os.File, writes bool) (bool, error) {
	for i, f := range handles {
		mode := unix.LOCK_SH
		if writes && i == len(handles)-1 {
			mode = unix.LOCK_EX
		}
		err := unix.Flock(int(f.Fd()), mode|unix.LOCK_NB)
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EINTR) {
			return false, nil
		}
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EBADF) {
			return false, errors.ErrUnsupported
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

// unchangedGenerationDirectory checks that the locked directory still occupies its
// original path.
//
// Takes handles ([]*os.File) which lists the open directories.
// Takes paths ([]string) which lists their paths and any missing suffix.
// Takes missing (bool) which requests a check that the next directory still does not
// exist.
//
// Returns bool which reports whether the path still matches the handles.
// Returns error when a directory cannot be inspected.
func unchangedGenerationDirectory(handles []*os.File, paths []string, missing bool) (bool, error) {
	last := len(handles) - 1
	if missing {
		if _, err := os.Stat(paths[last+1]); !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	}
	held, err := handles[last].Stat()
	if err != nil {
		return false, err
	}
	current, err := os.Stat(paths[last])
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && os.SameFile(held, current), err
}

// openGenerationDirectories opens each directory until a path is missing or unreadable.
//
// Takes paths ([]string) which lists directories from root to leaf.
//
// Returns []*os.File which contains the open prefix and must be closed by the caller.
// Returns error when a directory cannot be opened. Unexpected failures close all handles.
func openGenerationDirectories(paths []string) ([]*os.File, error) {
	var files []*os.File
	for _, path := range paths {
		fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_DIRECTORY, 0)
		if (errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission)) && len(files) > 0 {
			return files, err
		}
		if err != nil {
			for _, open := range files {
				_ = open.Close()
			}
			return nil, &os.PathError{Op: "open", Path: path, Err: err}
		}
		files = append(files, os.NewFile(uintptr(fd), path))
	}
	return files, nil
}
