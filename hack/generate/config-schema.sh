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

# hack/generate/config-schema.sh - Generate the config and analysis JSON Schemas from their Go types
#
# Usage:
#   ./hack/generate/config-schema.sh              Rewrite docs/reference/sgl.schema.json
#   ./hack/generate/config-schema.sh --validate   Fail when docs/reference/sgl.schema.json is stale
#   ./hack/generate/config-schema.sh --analysis [--validate]   Generate or check analysis.schema.json

# shellcheck source=../lib/init.sh
source "$(dirname "$0")/../lib/init.sh"

# Name of the selected schema, used in messages and make targets.
SCHEMA_NAME="config"

# Schema file, relative to SEAGULL_ROOT.
SCHEMA_FILE="docs/reference/sgl.schema.json"

# CLI command that prints the selected schema.
SCHEMA_COMMAND=(config schema)

# Absolute path of the committed schema.
OUTPUT_FILE=""

# Whether to check the committed file instead of rewriting it.
VALIDATE=false

# validate_args selects the schema and the mode.
# Globals:
#   SCHEMA_NAME - Set
#   SCHEMA_FILE - Set
#   SCHEMA_COMMAND - Set
#   OUTPUT_FILE - Set
#   VALIDATE - Set
# Arguments:
#   $1 - Optional --analysis to select the analysis schema
#   $2 - Optional --validate (or $1 when --analysis is absent)
validate_args() {
    if [[ "${1:-}" == "--analysis" ]]; then
        shift
        SCHEMA_NAME="analysis"
        SCHEMA_FILE="docs/reference/analysis.schema.json"
        SCHEMA_COMMAND=(analyse --schema)
    fi
    if [[ "${1:-}" == "--validate" ]]; then
        VALIDATE=true
    fi
    OUTPUT_FILE="${SEAGULL_ROOT}/${SCHEMA_FILE}"
}

# generate_schema renders the schema into a file.
# Globals:
#   SCHEMA_COMMAND - Read
# Arguments:
#   $1 - File to write
generate_schema() {
    "${GO}" run ./cmd/sgl "${SCHEMA_COMMAND[@]}" > "$1"
}

# validate_schema fails when the committed schema no longer matches the config structs.
# Globals:
#   OUTPUT_FILE - Read
#   SCHEMA_FILE - Read
#   SCHEMA_NAME - Read
# Arguments:
#   $1 - File holding the freshly rendered schema
validate_schema() {
    if ! diff -u "$OUTPUT_FILE" "$1" >&2; then
        seagull::log::error "${SCHEMA_FILE} is stale"
        seagull::log::info "Regenerate with: make generate-${SCHEMA_NAME}-schema"
        exit 1
    fi
}

# main generates or validates the selected JSON Schema.
# Globals:
#   OUTPUT_FILE - Read
#   SCHEMA_NAME - Read
#   VALIDATE - Read
# Arguments:
#   $@ - Optional --analysis and --validate flags
main() {
    validate_args "$@"

    local rendered
    rendered=$(mktemp)
    # shellcheck disable=SC2064
    trap "rm -f '${rendered}'" EXIT

    if [[ "$VALIDATE" == true ]]; then
        seagull::log::header "Validating the ${SCHEMA_NAME} JSON Schema"
        generate_schema "$rendered"
        validate_schema "$rendered"
        seagull::log::footer
        seagull::log::success "${SCHEMA_NAME} JSON Schema is up to date"
        return 0
    fi

    seagull::log::header "Generating the ${SCHEMA_NAME} JSON Schema"

    generate_schema "$rendered"
    cp "$rendered" "$OUTPUT_FILE"

    seagull::log::footer
    seagull::log::success "${SCHEMA_NAME} JSON Schema generation complete!"
}

main "$@"
