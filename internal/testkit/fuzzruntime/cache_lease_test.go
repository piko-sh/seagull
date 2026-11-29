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
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func exitedProcess(t *testing.T) int {
	t.Helper()
	command := exec.Command("true")
	require.NoError(t, command.Run())
	return command.Process.Pid
}

func plantLease(t *testing.T, root string, owner cacheLeaseOwner) {
	t.Helper()
	_, err := OpenProgramCache(root, 12, 2)
	require.NoError(t, err)
	content, err := json.Marshal(owner)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, cacheLeaseDirectory, cacheLeaseOwnerName), content, 0o600))
}

func TestProgramCacheTakesOverOnlyADeadWorkerOfItsOwnCommand(t *testing.T) {
	dead := exitedProcess(t)
	testCases := []struct {
		name     string
		token    string
		owner    cacheLeaseOwner
		takeOver bool
	}{
		{name: "a dead worker of the same command", token: "command-a", owner: cacheLeaseOwner{CommandToken: "command-a", PID: dead}, takeOver: true},
		{name: "a live worker of the same command", token: "command-a", owner: cacheLeaseOwner{CommandToken: "command-a", PID: os.Getppid()}, takeOver: false},
		{name: "a dead worker of another command", token: "command-a", owner: cacheLeaseOwner{CommandToken: "command-b", PID: dead}, takeOver: false},
		{name: "a dead worker outside a campaign", token: "", owner: cacheLeaseOwner{CommandToken: "", PID: dead}, takeOver: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv(cacheCampaignVariable, testCase.token)
			root := filepath.Join(t.TempDir(), "compiled")
			plantLease(t, root, testCase.owner)

			cache, err := OpenProgramCache(root, 12, 2)

			if !testCase.takeOver {
				require.ErrorContains(t, err, "compiled cache ownership")
				return
			}
			require.NoError(t, err)
			content, err := os.ReadFile(filepath.Join(root, cacheLeaseDirectory, cacheLeaseOwnerName))
			require.NoError(t, err)
			var owner cacheLeaseOwner
			require.NoError(t, json.Unmarshal(content, &owner))
			require.Equal(t, os.Getpid(), owner.PID)
			require.NoError(t, cache.Close())
		})
	}
}

func TestProgramCacheLeavesALeaseHoldingOtherFiles(t *testing.T) {
	t.Setenv(cacheCampaignVariable, "command-a")
	root := filepath.Join(t.TempDir(), "compiled")
	plantLease(t, root, cacheLeaseOwner{CommandToken: "command-a", PID: exitedProcess(t)})
	require.NoError(t, os.WriteFile(filepath.Join(root, cacheLeaseDirectory, "unexpected"), []byte("keep"), 0o600))

	_, err := OpenProgramCache(root, 12, 2)

	require.ErrorContains(t, err, "compiled cache ownership")
}
