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

# hack/lib/fuzz-resources.sh - Managed storage and resource limits for fuzz campaigns
#
# Claims the campaign workspace, watches its disk use and free space, and
# cleans or cancels only what the campaign owns. It declares the workspace
# path globals; the remaining campaign state lives in hack/lib/fuzz.sh, which
# sources this file.
#
# This file should be sourced, not executed directly.
# All functions are namespaced with seagull::fuzz::

# Prevent double-sourcing
if [[ -n "${_SEAGULL_FUZZ_RESOURCES_LOADED:-}" ]]; then
    return 0
fi
readonly _SEAGULL_FUZZ_RESOURCES_LOADED=1

# Canonical path of the owned campaign workspace.
FUZZ_ROOT=""

# Go build cache that receives campaign data.
FUZZ_CACHE=""

# Temporary directory that receives campaign data.
FUZZ_TEMP=""

# seagull::fuzz::resource_check checks managed storage and affected filesystems.
# Records the peak managed disk use in the campaign artefacts when there are any.
# Globals:
#   FUZZ_MIN_FREE_MB - Read
#   FUZZ_MAX_DISK_MB - Read
#   FUZZ_CACHE - Read
#   FUZZ_MODULES - Read
#   FUZZ_TEMP - Read
#   FUZZ_TOOL - Read
#   FUZZ_ROOT - Read
#   ARTEFACTS - Read
# Outputs:
#   Writes the stop reason to stderr and the peak to ARTEFACTS/peak-disk-kib.txt
# Returns:
#   0 while within limits, 1 otherwise
seagull::fuzz::resource_check() {
    local used
    local previous=0

    if ! seagull::fuzz::space "${FUZZ_MIN_FREE_MB:?}" "$FUZZ_CACHE" "${FUZZ_MODULES:?}" "$FUZZ_TEMP"; then
        return 1
    fi
    if ! used=$("${FUZZ_TOOL:?}" disk-usage "$FUZZ_ROOT"); then
        return 1
    fi
    if [[ ! "$used" =~ ^[0-9]+$ ]]; then
        return 1
    fi

    if [[ -n "${ARTEFACTS:-}" ]]; then
        if [[ -f "$ARTEFACTS/peak-disk-kib.txt" ]]; then
            read -r previous < "$ARTEFACTS/peak-disk-kib.txt"
        fi
        if (( used > previous )); then
            printf '%s\n' "$used" > "$ARTEFACTS/peak-disk-kib.txt"
        fi
    fi

    if (( used >= ${FUZZ_MAX_DISK_MB:?} * 1024 )); then
        printf 'Managed fuzz storage reached %s MiB. The stop threshold is %s MiB.\n' "$((used / 1024))" "$FUZZ_MAX_DISK_MB" >&2
        return 1
    fi
}

# seagull::fuzz::storage creates an exclusively owned campaign workspace.
# Takes the workspace lock, installs the traps that release it, and points the Go
# caches and temporary files into the workspace.
# Globals:
#   SEAGULL_FUZZ_ROOT - Read, the requested workspace
#   SEAGULL_ROOT - Read
#   FUZZ_ROOT - Set
#   FUZZ_CACHE - Set
#   FUZZ_TEMP - Set
#   FUZZ_MODULES - Read
#   FUZZ_MIN_FREE_MB - Read
#   FUZZ_MAX_DISK_MB - Read
#   GOCACHE, GOTMPDIR, TMPDIR, GOPROXY, GOMODCACHE - Set and exported
#   SEAGULL_FUZZ_MANAGED_ROOT, SEAGULL_FUZZ_MIN_FREE_MB, SEAGULL_FUZZ_MAX_DISK_MB - Set and exported
# Returns:
#   0 once the workspace is owned, 1 otherwise
seagull::fuzz::storage() {
    local requested="${SEAGULL_FUZZ_ROOT:-$SEAGULL_ROOT/.cache/seagull-fuzz}"
    local parent
    local child

    if ! seagull::fuzz::tool; then
        return 1
    fi
    if [[ "$requested" != /* ]]; then
        requested="$SEAGULL_ROOT/$requested"
    fi
    parent="$requested"
    while [[ "$parent" != / ]]; do
        if [[ -L "$parent" ]]; then
            printf 'Fuzz storage must not traverse a symlink: %s\n' "$parent" >&2
            return 1
        fi
        parent=$(dirname "$parent")
    done

    mkdir -p "$requested"
    FUZZ_ROOT=$(cd "$requested" && pwd -P)
    if [[ ! -f "$FUZZ_ROOT/.seagull-fuzz-owner" ]]; then
        if [[ -n $(find "$FUZZ_ROOT" -mindepth 1 -maxdepth 1 -print -quit) ]]; then
            printf 'Refusing to claim a non-empty fuzz workspace: %s\n' "$FUZZ_ROOT" >&2
            return 1
        fi
        printf 'seagull-fuzz-v1\n' > "$FUZZ_ROOT/.seagull-fuzz-owner"
    fi
    if [[ $(cat "$FUZZ_ROOT/.seagull-fuzz-owner") != seagull-fuzz-v1 ]]; then
        return 1
    fi
    if ! mkdir "$FUZZ_ROOT/active" 2>/dev/null; then
        printf 'A campaign owns %s/active. Inspect its owner before removing a stale lock.\n' "$FUZZ_ROOT" >&2
        return 1
    fi
    printf '%s\n' "$$" > "$FUZZ_ROOT/active/pid"
    trap 'rm -f "$FUZZ_ROOT/active/pid"; rmdir "$FUZZ_ROOT/active"' EXIT
    trap 'seagull::fuzz::cancel; exit 130' INT
    trap 'seagull::fuzz::cancel; exit 143' TERM

    for child in cache tmp runs programs; do
        if [[ -L "$FUZZ_ROOT/$child" ]]; then
            printf 'Refusing a symlink in managed storage: %s\n' "$child" >&2
            return 1
        fi
    done
    mkdir -p "$FUZZ_ROOT/cache" "$FUZZ_ROOT/tmp" "$FUZZ_ROOT/runs" "$FUZZ_ROOT/programs"
    FUZZ_CACHE="$FUZZ_ROOT/cache"
    FUZZ_TEMP="$FUZZ_ROOT/tmp"
    export GOCACHE="$FUZZ_CACHE" GOTMPDIR="$FUZZ_TEMP" TMPDIR="$FUZZ_TEMP"
    export GOPROXY=off
    export SEAGULL_FUZZ_MANAGED_ROOT="$FUZZ_ROOT" GOMODCACHE="$FUZZ_MODULES"
    export SEAGULL_FUZZ_MIN_FREE_MB="$FUZZ_MIN_FREE_MB" SEAGULL_FUZZ_MAX_DISK_MB="$FUZZ_MAX_DISK_MB"
}

# seagull::fuzz::interrupt stops only the active command owned by this campaign.
# Interrupts the coordinator once it is known, and otherwise terminates the launcher.
# Arguments:
#   $1 - Coordinator process ID file, beside the launcher's launcher.pid
seagull::fuzz::interrupt() {
    local coordinator="$1"
    local process
    local launcher

    if [[ -s "$coordinator" ]]; then
        read -r process < "$coordinator"
        if [[ "$process" =~ ^[1-9][0-9]*$ ]]; then
            kill -INT "$process" 2>/dev/null || true
        fi
    elif [[ -s "${coordinator%/*}/launcher.pid" ]]; then
        read -r launcher < "${coordinator%/*}/launcher.pid"
        if [[ "$launcher" =~ ^[1-9][0-9]*$ ]]; then
            kill -TERM "$launcher" 2>/dev/null || true
        fi
    fi
}

# seagull::fuzz::clean removes only selected disposable data in an owned workspace.
# Globals:
#   FUZZ_ROOT - Read
# Arguments:
#   $1 - Scope: cache, temporary or all
#   $2 - yes to remove the data, anything else to preview it
# Outputs:
#   Writes the size of each selected directory to stdout
# Returns:
#   0 on success, 1 while compiled programs are leased, 2 for an unknown scope
seagull::fuzz::clean() {
    local scope="$1"
    local apply="$2"
    local child
    local -a directories=()

    case "$scope" in
        cache)
            directories=(cache programs)
            ;;
        temporary)
            directories=(tmp)
            ;;
        all)
            directories=(cache programs tmp)
            ;;
        *)
            printf 'Cleanup scope must be cache, temporary or all.\n' >&2
            return 2
            ;;
    esac
    if [[ "$scope" != temporary && -e "$FUZZ_ROOT/programs/lease" ]]; then
        printf 'Compiled programs are leased by a worker. Inspect the lease before cleanup.\n' >&2
        return 1
    fi

    for child in "${directories[@]}"; do
        du -sh "$FUZZ_ROOT/$child"
        if [[ "$apply" == yes ]]; then
            find "$FUZZ_ROOT/$child" -xdev -mindepth 1 -delete
        fi
    done
    if [[ "$apply" != yes ]]; then
        printf 'Preview only. Add --apply yes to remove this disposable data.\n'
    fi
}

# seagull::fuzz::cancel waits for owned command cleanup before releasing the lock.
# Globals:
#   FUZZ_ACTIVE_METADATA - Read
#   FUZZ_PIPELINE_PID - Read
# Outputs:
#   Writes interrupted to the active command's outcome.txt
seagull::fuzz::cancel() {
    local process

    if [[ -n "${FUZZ_ACTIVE_METADATA:-}" && -s "$FUZZ_ACTIVE_METADATA/launcher.pid" ]]; then
        printf 'interrupted\n' > "$FUZZ_ACTIVE_METADATA/outcome.txt"
        read -r process < "$FUZZ_ACTIVE_METADATA/launcher.pid"
        if [[ "$process" =~ ^[1-9][0-9]*$ ]]; then
            kill -TERM "$process" 2>/dev/null || true
        fi
    fi
    if [[ -n "${FUZZ_PIPELINE_PID:-}" ]]; then
        wait "$FUZZ_PIPELINE_PID" 2>/dev/null || true
    fi
}
