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

package fuzzruntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// cacheLeaseBytes bounds the lease record a worker reads before taking a lease over.
const cacheLeaseBytes = 4096

// cacheLeaseOwner is the record a worker writes into the lease directory.
type cacheLeaseOwner struct {
	// CommandToken names the campaign command that started the worker.
	CommandToken string

	// PID is the worker's process identifier.
	PID int
}

// takeOverDeadLease removes a lease left by a worker of the same command that has died
// without closing the cache, as a crashed fuzz worker does before the fuzz engine starts
// another worker to minimise the crash.
//
// A lease of another command, of a live worker, or one that cannot be read safely is left
// alone, so the caller's own attempt to take the lease then fails as before.
//
// Takes root (string) which is the cache directory.
//
// Returns error when a dead worker's lease cannot be removed.
func takeOverDeadLease(root string) error {
	lease := filepath.Join(root, cacheLeaseDirectory)
	owner := filepath.Join(lease, cacheLeaseOwnerName)
	record, ok := readCacheLeaseOwner(lease, owner)
	if !ok {
		return nil
	}
	token := os.Getenv(cacheCampaignVariable)
	if token == "" || record.CommandToken != token || record.PID <= 0 || record.PID == os.Getpid() {
		return nil
	}
	if !processGone(record.PID) {
		return nil
	}
	if err := os.Remove(owner); err != nil {
		return fmt.Errorf("taking over a dead worker's compiled cache lease: %w", err)
	}
	if err := os.Remove(lease); err != nil {
		return fmt.Errorf("taking over a dead worker's compiled cache lease: %w", err)
	}
	return nil
}

// readCacheLeaseOwner reads a lease record when the lease is a plain directory holding a
// small regular file and nothing else.
//
// Takes lease (string) which is the lease directory.
// Takes owner (string) which is the record inside it.
//
// Returns cacheLeaseOwner which is the record.
// Returns bool which is false when there is no lease or it is not safe to read.
func readCacheLeaseOwner(lease, owner string) (cacheLeaseOwner, bool) {
	leaseInfo, err := os.Lstat(lease)
	if err != nil || !leaseInfo.IsDir() {
		return cacheLeaseOwner{}, false
	}
	names, err := os.ReadDir(lease)
	if err != nil || len(names) != 1 || names[0].Name() != cacheLeaseOwnerName {
		return cacheLeaseOwner{}, false
	}
	ownerInfo, err := os.Lstat(owner)
	if err != nil || ownerInfo.Mode()&fs.ModeType != 0 || ownerInfo.Size() > cacheLeaseBytes {
		return cacheLeaseOwner{}, false
	}
	file, err := cacheOpenFile(owner, os.O_RDONLY, 0)
	if err != nil {
		return cacheLeaseOwner{}, false
	}
	content, readErr := readBounded(file, cacheLeaseBytes)
	if err := errors.Join(readErr, file.Close()); err != nil {
		return cacheLeaseOwner{}, false
	}
	var record cacheLeaseOwner
	if err := json.Unmarshal(content, &record); err != nil {
		return cacheLeaseOwner{}, false
	}
	return record, true
}
