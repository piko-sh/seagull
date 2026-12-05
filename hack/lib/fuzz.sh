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

# hack/lib/fuzz.sh - Helpers for manual fuzz campaigns and their reviewable artefacts
#
# Builds the fuzz tool, checks target prerequisites, runs seed audits and
# captures each target's output and timing. The caller sets FUZZ_MODULES,
# FUZZ_MIN_FREE_MB, FUZZ_MAX_DISK_MB and ARTEFACTS before using the resource
# helpers in hack/lib/fuzz-resources.sh.
#
# This file should be sourced, not executed directly.
# All functions are namespaced with seagull::fuzz::

# Prevent double-sourcing
if [[ -n "${_SEAGULL_FUZZ_LOADED:-}" ]]; then
    return 0
fi
readonly _SEAGULL_FUZZ_LOADED=1

# Path of the built or supplied fuzz tool, empty until seagull::fuzz::tool runs.
FUZZ_TOOL=""

# Metadata directory of the command running now, read by the cancel trap.
FUZZ_ACTIVE_METADATA=""

# Process ID of the background command or pipeline running now.
FUZZ_PIPELINE_PID=""

# Outcome of the last failed seed audit, exported once an audit starts.
FUZZ_AUDIT_STATUS=""

# shellcheck source=./fuzz-resources.sh
source "$SEAGULL_LIB_DIR/fuzz-resources.sh"

# seagull::fuzz::tool builds the Go fuzz tool once into the checkout's bin directory.
# SEAGULL_FUZZ_TOOL names an already built tool instead.
# Globals:
#   FUZZ_TOOL - Read, and set to the tool's path
#   SEAGULL_FUZZ_TOOL - Read
#   SEAGULL_LIB_DIR - Read
#   GO - Read
# Returns:
#   0 once the tool is available, 1 otherwise
seagull::fuzz::tool() {
    local checkout

    if [[ -n "${FUZZ_TOOL:-}" ]]; then
        return 0
    fi
    if [[ -n "${SEAGULL_FUZZ_TOOL:-}" ]]; then
        if [[ ! -x "$SEAGULL_FUZZ_TOOL" ]]; then
            printf 'SEAGULL_FUZZ_TOOL is not executable: %s\n' "$SEAGULL_FUZZ_TOOL" >&2
            return 1
        fi
        FUZZ_TOOL="$SEAGULL_FUZZ_TOOL"
        return 0
    fi
    # The tool builds from the checkout holding these scripts, whatever SEAGULL_ROOT names.
    checkout=$(cd -P "$SEAGULL_LIB_DIR/../.." && pwd)
    if ! (cd "$checkout" && "$GO" build -o bin/fuzztool ./cmd/internal/fuzztool); then
        printf 'The fuzz tool did not build.\n' >&2
        return 1
    fi
    FUZZ_TOOL="$checkout/bin/fuzztool"
}

# seagull::fuzz::space checks the filesystems that receive campaign data.
# Globals:
#   SEAGULL_ROOT - Read
#   TMPDIR - Read
# Arguments:
#   $1 - Minimum free space in MiB
#   $2 - Go build cache
#   $3 - Go module cache
#   $4 - Temporary directory
# Returns:
#   0 if every filesystem has the space, 1 otherwise
seagull::fuzz::space() {
    local minimum="$1"
    local cache="$2"
    local modules="$3"
    local temporary="$4"
    local location
    local available
    local required

    for location in "$SEAGULL_ROOT" "${TMPDIR:-/tmp}" "$temporary" "$cache" "$modules"; do
        while [[ ! -d "$location" ]]; do
            location=$(dirname "$location")
        done
        available=$(df -Pk "$location" | awk 'NR == 2 {print $4}')
        required=$((minimum * 1024))
        if [[ ! "$available" =~ ^[0-9]+$ ]] || (( available < required )); then
            printf 'Insufficient space at %s. Require %s MiB free. No cache was deleted.\n' "$location" "$minimum" >&2
            return 1
        fi
    done
}

# seagull::fuzz::prerequisites checks explicit target requirements.
# Globals:
#   GO - Read
#   SEAGULL_ROOT - Read
# Arguments:
#   $1 - Comma-separated registry prerequisites
#   $2 - Target module directory, relative to SEAGULL_ROOT
# Returns:
#   0 if every prerequisite holds, 1 otherwise
seagull::fuzz::prerequisites() {
    local module="$2"
    local requirement
    local enabled
    local compiler
    local platform
    local -a requirements

    IFS=',' read -r -a requirements <<< "$1"
    for requirement in "${requirements[@]}"; do
        case "$requirement" in
            go)
                if ! command -v "$GO" >/dev/null; then
                    printf 'Go is required.\n' >&2
                    return 1
                fi
                ;;
            cgo)
                enabled=$("$GO" env CGO_ENABLED)
                compiler=$("$GO" env CC)
                if [[ "$enabled" != 1 ]]; then
                    printf 'This target requires CGO_ENABLED=1.\n' >&2
                    return 1
                fi
                if ! command -v "${compiler%% *}" >/dev/null; then
                    printf 'Missing C compiler %s.\n' "$compiler" >&2
                    return 1
                fi
                ;;
            docker)
                if ! command -v docker >/dev/null; then
                    printf 'This target requires Docker.\n' >&2
                    return 1
                fi
                if ! docker info --format '{{.ServerVersion}}' >/dev/null; then
                    printf 'Docker is unavailable.\n' >&2
                    return 1
                fi
                ;;
            embedded-postgres)
                platform=$("$GO" env GOOS)
                case "$platform" in
                    linux|darwin)
                        ;;
                    *)
                        printf 'Embedded PostgreSQL requires Linux or macOS.\n' >&2
                        return 1
                        ;;
                esac
                if [[ $(id -u) == 0 ]]; then
                    printf 'Embedded PostgreSQL cannot run as root.\n' >&2
                    return 1
                fi
                ;;
            cached-modules)
                if ! (cd "$SEAGULL_ROOT/$module" && GOPROXY=off "$GO" list -m all >/dev/null); then
                    printf 'Prepare pinned dependencies with the ordinary compile suite before fuzzing.\n' >&2
                    return 1
                fi
                ;;
            *)
                printf 'Unknown registry prerequisite %s.\n' "$requirement" >&2
                return 1
                ;;
        esac
    done
}

# seagull::fuzz::capture retains output and times mutation after the baseline.
# Reads the command's output from stdin, checks resources every five seconds, and
# interrupts the coordinator once the mutation budget has elapsed.
# Arguments:
#   $1 - Log file that receives the output
#   $2 - Timing file to write
#   $3 - SECONDS value when the command started
#   $4 - Fuzz or test function name
#   $5 - Mutation budget in seconds, 0 for none
#   $6 - Coordinator process ID file, empty for none
# Outputs:
#   Appends to the log and writes phase timings to the timing file
# Returns:
#   0 unless a resource limit stopped the command or the coordinator was unreadable
seagull::fuzz::capture() {
    local log="$1"
    local timing="$2"
    local began="$3"
    local function="$4"
    local budget="${5:-0}"
    local coordinator="${6:-}"
    local line
    local partial=''
    local baseline_end=''
    local mutation_end=''
    local reached=false
    local completed=false
    local minimising=false
    local remaining
    local read_status
    local process
    local checked=$SECONDS
    local stopped=false
    local -a read_options

    while true; do
        read_options=(-r -t 5)
        if (( SECONDS - checked >= 5 )) && [[ "$stopped" == false ]]; then
            checked=$SECONDS
            if ! seagull::fuzz::resource_check >> "$log" 2>&1; then
                if [[ -n "$coordinator" ]]; then
                    printf 'resource-stopped\n' > "${coordinator%/*}/outcome.txt"
                fi
                seagull::fuzz::interrupt "$coordinator"
                stopped=true
            fi
        fi
        if (( budget > 0 )) && [[ -n "$baseline_end" && -z "$mutation_end" && "$completed" == false && "$minimising" == false ]]; then
            # Round up so the shell clock cannot shorten the requested duration.
            remaining=$((baseline_end + budget + 1 - SECONDS))
            if (( remaining <= 0 )); then
                if ! read -r process < "$coordinator"; then
                    return 1
                fi
                if [[ ! "$process" =~ ^[1-9][0-9]*$ ]]; then
                    return 1
                fi
                # A coordinator that already exited needs no interrupt, and its output is still read.
                kill -INT "$process" 2>/dev/null || true
                completed=true
            else
                if (( remaining < 5 )); then
                    read_options=(-r -t "$remaining")
                fi
            fi
        fi
        if IFS= read -r "${read_options[@]}" line; then
            line="$partial$line"
            partial=''
            printf '%s\n' "$line" >> "$log"
            if [[ "$line" == "=== RUN   $function" ]]; then
                reached=true
            fi
            if [[ "$line" == *'now fuzzing with '* && -z "$baseline_end" ]]; then
                baseline_end=$SECONDS
            fi
            if [[ "$line" == 'fuzz: minimizing '* ]]; then
                minimising=true
            fi
            if [[ "$line" == *'--- PASS: '* || "$line" == *'--- FAIL: '* ]]; then
                if [[ -n "$baseline_end" && -z "$mutation_end" ]]; then
                    mutation_end=$SECONDS
                fi
            fi
        else
            read_status=$?
            partial+="$line"
            # A timed read resumes the loop so the coordinator receives its interrupt.
            if (( read_status <= 128 )); then
                break
            fi
        fi
    done

    if [[ -n "$partial" ]]; then
        printf '%s' "$partial" >> "$log"
    fi
    if [[ -n "$baseline_end" ]]; then
        printf 'setup_seconds=%s\nmutation_and_minimisation_seconds=%s\ncleanup_seconds=%s\n' \
            "$((baseline_end - began))" "$((${mutation_end:-SECONDS} - baseline_end))" "$((SECONDS - ${mutation_end:-SECONDS}))" > "$timing"
    else
        printf 'setup_seconds=%s\nmutation_and_minimisation_seconds=0\ncleanup_seconds=0\n' "$((SECONDS - began))" > "$timing"
    fi
    printf 'target_reached=%s\nmutation_budget_completed=%s\n' "$reached" "$completed" >> "$timing"
    [[ "$stopped" == false ]]
}

# seagull::fuzz::engine_name prints the engine a fuzz configuration runs, which names its
# dialect package and the metadata its targets record. sqlite_cgo runs SQLite through
# another driver and mysql84 runs MySQL 8.4.
# Arguments:
#   $1 - Fuzz configuration engine
# Outputs:
#   Writes the engine name to stdout
seagull::fuzz::engine_name() {
    case "$1" in
        sqlite_cgo)
            printf 'sqlite\n'
            ;;
        mysql84)
            printf 'mysql\n'
            ;;
        *)
            printf '%s\n' "$1"
            ;;
    esac
}

# seagull::fuzz::audit checks seed reach before mutation begins.
# Mutation runs also gate on the target's own seeds.
# Globals:
#   FUZZ_AUDIT_STATUS - Set and exported with the failure outcome
#   FUZZ_ACTIVE_METADATA - Set and exported
#   FUZZ_PIPELINE_PID - Set
#   FUZZ_TOOL - Read
#   SEAGULL_ROOT - Read
#   GO - Read
# Arguments:
#   $1 - Engine, empty for none
#   $2 - Go package
#   $3 - Fuzz function
#   $4 - Module directory, relative to SEAGULL_ROOT
#   $5 - Campaign artefacts directory
#   $6 - Action
#   $7 - Target name
#   $8 - Build tags
#   $9 - go test timeout
# Outputs:
#   Writes the tail of a failed audit log to stdout
# Returns:
#   0 if the seeds reach their oracles, 1 otherwise
seagull::fuzz::audit() {
    local engine="$1"
    local package="$2"
    local function="$3"
    local module="$4"
    local artefacts="$5"
    local action="$6"
    local name="$7"
    local tags="$8"
    local timeout="$9"
    local audit
    local engine_name
    local metadata
    local -a arguments

    export FUZZ_AUDIT_STATUS=seed-audit-failed
    if [[ -n "$engine" ]]; then
        engine_name=$(seagull::fuzz::engine_name "$engine")
        audit="$artefacts/$engine_name-seed-audit.log"
    fi
    if [[ -n "$engine" && ! -f "$audit" ]]; then
        arguments=(test -count=1 -v -timeout=10m '-run=^TestFuzzCorpusAudit$' "./internal/dialect/$engine_name")
        metadata="${audit%.log}-metadata"
        mkdir -p "$metadata"
        export FUZZ_ACTIVE_METADATA="$metadata"
        (cd "$SEAGULL_ROOT" && export SEAGULL_FUZZ_METADATA_DIR="$metadata" &&
            exec "$FUZZ_TOOL" command "$GO" "${arguments[@]}") > "$audit" 2>&1 &
        FUZZ_PIPELINE_PID=$!
        if ! wait "$FUZZ_PIPELINE_PID"; then
            if [[ -f "$metadata/outcome.txt" ]]; then
                read -r FUZZ_AUDIT_STATUS < "$metadata/outcome.txt"
            fi
            tail -n 25 "$audit"
            return 1
        fi
        if ! grep -q 'structured coverage for ' "$audit"; then
            printf 'Seed audit reached no structured feature oracle.\n' >&2
            return 1
        fi
    fi
    if [[ "$action" == run || "$action" == campaign ]]; then
        seagull::fuzz::seed_gate "$package" "$function" "$module" "$artefacts" "$name" "$tags" "$timeout"
    fi
}

# seagull::fuzz::seed_gate runs a target's seeds before its mutation phase.
# Globals:
#   FUZZ_AUDIT_STATUS - Set and exported with the failure outcome
#   FUZZ_ACTIVE_METADATA - Set and exported
#   FUZZ_PIPELINE_PID - Set
#   FUZZ_TOOL - Read
#   SEAGULL_ROOT - Read
#   GO - Read
# Arguments:
#   $1 - Go package
#   $2 - Fuzz function
#   $3 - Module directory, relative to SEAGULL_ROOT
#   $4 - Campaign artefacts directory
#   $5 - Target name
#   $6 - Build tags
#   $7 - go test timeout
# Outputs:
#   Writes the tail of a failed seed log to stdout
# Returns:
#   0 if the seeds pass and reach the target, 1 otherwise
seagull::fuzz::seed_gate() {
    local package="$1"
    local function="$2"
    local module="$3"
    local artefacts="$4"
    local name="$5"
    local tags="$6"
    local timeout="$7"
    local audit="$artefacts/${name//\//-}-seed-audit.log"
    local metadata
    local outcome
    local -a arguments=(test -count=1 -v "-timeout=$timeout" "-run=^${function}$")

    if [[ -n "$tags" ]]; then
        arguments+=(-tags "$tags")
    fi
    arguments+=("$package")
    metadata="${audit%.log}-metadata"
    mkdir -p "$metadata"
    export FUZZ_ACTIVE_METADATA="$metadata"
    (cd "$SEAGULL_ROOT/$module" && export SEAGULL_FUZZ_METADATA_DIR="$metadata" &&
        exec "$FUZZ_TOOL" command "$GO" "${arguments[@]}") > "$audit" 2>&1 &
    FUZZ_PIPELINE_PID=$!
    if wait "$FUZZ_PIPELINE_PID"; then
        if ! grep -Fq "=== RUN   $function" "$audit"; then
            printf 'Seed audit reached no registered target.\n' >&2
            return 1
        fi
        return 0
    fi
    if [[ -f "$metadata/outcome.txt" ]]; then
        read -r outcome < "$metadata/outcome.txt"
        export FUZZ_AUDIT_STATUS="$outcome"
    fi
    tail -n 25 "$audit"
    return 1
}
