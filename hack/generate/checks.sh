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

# hack/generate/checks.sh - Generate the Go suite adapters and fuzz campaign manifest
#
# Usage:
#   ./hack/generate/checks.sh             # Regenerate the checked-in outputs
#   ./hack/generate/checks.sh --validate  # Verify the checked-in outputs

# shellcheck source=../lib/init.sh
source "$(dirname "$0")/../lib/init.sh"

# main runs the check generator over the repository.
# Arguments:
#   $@ - Flags passed to checkgen, such as --validate
main() {
    "${GO}" run ./tests/integration/internal/harness/cmd/checkgen -root "${SEAGULL_ROOT}" "$@"
}

main "$@"
