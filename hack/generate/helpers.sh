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

# hack/generate/helpers.sh - Generate the helper templates from their go/ast builders
#
# The helper templates in the emitters' source packages are written by
# internal/helpergen, which builds each one as a go/ast syntax tree. Edit the builders
# there, not the generated files.
#
# Usage:
#   ./hack/generate/helpers.sh              Rewrite the helper templates
#   ./hack/generate/helpers.sh --validate   Fail when a helper template is stale

# shellcheck source=../lib/init.sh
source "$(dirname "$0")/../lib/init.sh"

# The command that writes the templates.
readonly GENERATOR="./cmd/internal/genhelpers"

# main generates or validates the helper templates.
# Globals:
#   GENERATOR - Read
# Arguments:
#   $1 - --validate to check the templates instead of rewriting them
main() {
    if [[ "${1:-}" == "--validate" ]]; then
        seagull::log::header "Validating the helper templates"
        if ! "${GO}" run "${GENERATOR}" -validate; then
            seagull::log::info "Regenerate with: make generate-all"
            exit 1
        fi
        seagull::log::footer
        seagull::log::success "helper templates are up to date"
        return 0
    fi

    seagull::log::header "Generating the helper templates"
    "${GO}" run "${GENERATOR}"
    seagull::log::footer
    seagull::log::success "helper template generation complete!"
}

main "$@"
