#!/bin/bash
# Copyright 2026 PolitePixels Limited
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# This project stands against fascism, authoritarianism, and all forms of
# oppression. We built this to empower people, not to enable those who would
# strip others of their rights and dignity.

# hack/lib/fuzz-exec.sh - Record the fuzz coordinator, then run the test binary
#
# Go runs each fuzz test binary through this wrapper with
# -exec='bash hack/lib/fuzz-exec.sh'. It records its own process ID, which
# becomes the coordinator's once exec replaces the wrapper with the binary, so
# the campaign can interrupt exactly that process.
#
# The wrapper does not source lib/init.sh: that would change the test binary's
# working directory to the repository root and load libraries on every launch.
# It sets the same strict options itself.
#
# Usage:
#   bash ./hack/lib/fuzz-exec.sh <test binary> [arguments]
#
# Environment:
#   SEAGULL_FUZZ_COORDINATOR_PID - File that receives the coordinator process ID

set -o errexit
set -o nounset
set -o pipefail

# main records the coordinator before replacing this wrapper with its test binary.
# Globals:
#   SEAGULL_FUZZ_COORDINATOR_PID - Read
# Arguments:
#   $@ - Test binary and its arguments
main() {
    printf '%s\n' "$$" > "${SEAGULL_FUZZ_COORDINATOR_PID:?Missing coordinator file}"
    exec "$@"
}

main "$@"
