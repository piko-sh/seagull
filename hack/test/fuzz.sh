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

# hack/test/fuzz.sh - Run local fuzz seeds and campaigns
#
# Runs registered fuzz targets one at a time in managed storage, without
# changing CI or golden files. Each campaign keeps its logs, timings and
# provenance in a run directory under the managed workspace.
#
# Usage:
#   ./hack/test/fuzz.sh [action] [options]
#
# Actions:
#   list (default), seeds, run, campaign, soak, stress, clean, reduce, intake
#
# Options:
#   --target NAME, --lane LANE, --engine ENGINE  Select registered targets
#   --time DURATION, --workers N, --rounds N      Set budgets
#   --min-free-mib MIB, --max-disk-mib MIB        Set resource limits
#   --scope cache|temporary|all, --apply yes|no   Clean managed storage
#   --input FILE                                  Reduce a failing input
#   --resume DIR                                  Resume a stopped campaign
#   --source DIR, --manifest FILE                 Take in an external corpus
#   --stage A-E, --dry-run yes|no                 Run or plan a validation stage
#
# Examples:
#   make test-fuzz ARGS="list"
#   make test-fuzz ARGS="seeds --lane fast"
#   make test-fuzz ARGS="run --target postgres/generate --time 10m"
#   make test-fuzz ARGS="campaign --lane database --engine sqlite --time 30s"
#   make test-fuzz ARGS="campaign --stage B --dry-run yes"
#   make test-fuzz ARGS="stress --engine sqlite --rounds 2"
#
# Environment:
#   SEAGULL_FUZZ_ROOT        - Managed workspace (default: .cache/seagull-fuzz)
#   SEAGULL_FUZZ_TOOL        - Built fuzz tool to use instead of building one
#   SEAGULL_FUZZ_MIN_FREE_MB - Minimum free space in MiB (default: 5120)
#   SEAGULL_FUZZ_MAX_DISK_MB - Managed storage stop threshold in MiB (default: 8192)
#
# Exit codes:
#   0 - Every selected target passed
#   1 - A target failed, or a resource limit or a stage stopped the campaign
#   2 - Invalid arguments

# shellcheck source=../lib/init.sh
source "$(dirname "$0")/../lib/init.sh"

# shellcheck source=../lib/fuzz.sh
source "$(dirname "$0")/../lib/fuzz.sh"

# Registry entries, generated alongside the Go suite adapters by the check registry.
TARGETS=()

# Action to perform.
ACTION=""

# Target name that selects one registered target.
TARGET_FILTER=""

# Lane that selects registered targets.
LANE_FILTER=""

# Engine that selects registered targets.
ENGINE_FILTER=""

# Mutation time per target.
DURATION=10m

# Whether --time was given.
EXPLICIT_TIME=false

# Worker count that replaces each target's registered count.
WORKER_OVERRIDE=""

# Soak rounds or stress runs per target.
SOAK_ROUNDS=500

# Managed data the clean action selects.
CLEANUP_SCOPE=cache

# Whether the clean action removes its selection.
CLEANUP_APPLY=no

# Failing input to reduce.
REDUCE_INPUT=""

# Campaign directory to resume.
RESUME_DIR=""

# External corpus directory to take in.
INTAKE_SOURCE=""

# Manifest describing the external corpus.
INTAKE_MANIFEST=""

# Validation stage to run.
CAMPAIGN_STAGE=""

# Description of the validation stage.
STAGE_TITLE=""

# Pattern of the target names the validation stage selects.
STAGE_TARGETS=""

# Whether to print the plan without running anything.
DRY_RUN=no

# Minimum free space in MiB on each filesystem that receives campaign data.
FUZZ_MIN_FREE_MB="${SEAGULL_FUZZ_MIN_FREE_MB:-5120}"

# Managed storage in MiB at which the campaign stops.
FUZZ_MAX_DISK_MB="${SEAGULL_FUZZ_MAX_DISK_MB:-8192}"

# Go module cache that receives campaign data.
FUZZ_MODULES=""

# Options seen so far, space-separated with a leading and trailing space.
SEEN_OPTIONS=" "

# Mutation budget per target in seconds.
BUDGET_SECONDS=0

# Timeout passed to go test.
TEST_TIMEOUT=""

# Registry entries the filters select.
SELECTED=()

# Campaign directory that receives logs and results.
ARTEFACTS=""

# Count of targets that did not pass.
FAILURES=0

# load_targets reads the fuzz target registry.
# Globals:
#   SEAGULL_ROOT - Read
#   TARGETS - Modified with one registry entry per target
load_targets() {
    local target

    while IFS= read -r target; do
        TARGETS+=("$target")
    done < "${SEAGULL_ROOT}/hack/lib/fuzz-targets.txt"
}

# parse_arguments reads the action and its options.
# Globals:
#   ACTION, SEEN_OPTIONS and every option global - Set
# Arguments:
#   $1 - Action, list when absent
#   $@ - Options, each followed by its value
parse_arguments() {
    ACTION="${1:-list}"
    if [[ $# -ne 0 ]]; then
        shift
    fi

    while [[ $# -gt 0 ]]; do
        if [[ $# -lt 2 ]]; then
            printf 'Missing value for %s\n' "$1" >&2
            exit 2
        fi
        if [[ "$SEEN_OPTIONS" == *" $1 "* ]]; then
            printf 'Duplicate option %s\n' "$1" >&2
            exit 2
        fi
        SEEN_OPTIONS+="$1 "
        case "$1" in
            --target)
                TARGET_FILTER="$2"
                ;;
            --lane)
                LANE_FILTER="$2"
                ;;
            --engine)
                ENGINE_FILTER="$2"
                ;;
            --time)
                DURATION="$2"
                EXPLICIT_TIME=true
                ;;
            --workers)
                WORKER_OVERRIDE="$2"
                ;;
            --rounds)
                SOAK_ROUNDS="$2"
                ;;
            --min-free-mib)
                FUZZ_MIN_FREE_MB="$2"
                ;;
            --max-disk-mib)
                FUZZ_MAX_DISK_MB="$2"
                ;;
            --scope)
                CLEANUP_SCOPE="$2"
                ;;
            --apply)
                CLEANUP_APPLY="$2"
                ;;
            --input)
                REDUCE_INPUT="$2"
                ;;
            --resume)
                RESUME_DIR="$2"
                ;;
            --source)
                INTAKE_SOURCE="$2"
                ;;
            --manifest)
                INTAKE_MANIFEST="$2"
                ;;
            --stage)
                CAMPAIGN_STAGE="$2"
                ;;
            --dry-run)
                DRY_RUN="$2"
                ;;
            *)
                printf 'Unknown option %s\n' "$1" >&2
                exit 2
                ;;
        esac
        shift 2
    done
}

# validate_action checks the action and where --dry-run applies.
# Globals:
#   ACTION - Read
#   DRY_RUN - Read
#   SEEN_OPTIONS - Read
validate_action() {
    case "$ACTION" in
        list|seeds|run|campaign|soak|stress|clean|reduce|intake)
            ;;
        *)
            printf 'Unknown action %s\n' "$ACTION" >&2
            exit 2
            ;;
    esac
    if [[ "$DRY_RUN" != yes && "$DRY_RUN" != no ]]; then
        printf '%s\n' '--dry-run requires yes or no.' >&2
        exit 2
    fi
    case "$ACTION" in
        seeds|run|campaign|soak|stress)
            ;;
        *)
            if [[ "$SEEN_OPTIONS" == *" --dry-run "* ]]; then
                printf '%s does not accept --dry-run.\n' "$ACTION" >&2
                exit 2
            fi
            ;;
    esac
}

# apply_stage fixes the action, lanes and budgets of a validation campaign stage.
# Without a stage, stress defaults to 200 runs.
# Globals:
#   CAMPAIGN_STAGE - Read
#   SEEN_OPTIONS - Read
#   ACTION - Read, and set by stages A, D and E
#   DURATION - Set by stages B and C
#   SOAK_ROUNDS - Set by stages D and E, and for stress without --rounds
#   STAGE_TITLE - Set
#   STAGE_TARGETS - Set by stage C
apply_stage() {
    local option

    if [[ -n "$CAMPAIGN_STAGE" ]]; then
        if [[ "$ACTION" != campaign ]]; then
            printf '%s\n' '--stage requires the campaign action.' >&2
            exit 2
        fi
        for option in --time --rounds --workers --lane; do
            if [[ "$SEEN_OPTIONS" == *" $option "* ]]; then
                printf 'A stage sets its own budgets, so it does not accept %s.\n' "$option" >&2
                exit 2
            fi
        done
        case "$CAMPAIGN_STAGE" in
            A)
                ACTION=seeds
                STAGE_TITLE='Stage A: seed gates, the golden sweep and the function-spec audit on every target'
                ;;
            B)
                DURATION=10m
                STAGE_TITLE='Stage B: 10-minute mutation for every mutation target, one target at a time'
                ;;
            C)
                DURATION=1h
                STAGE_TARGETS='/(native-values|native-typed|native-builder|dml-model)$'
                STAGE_TITLE='Stage C: 1 hour of native values, typed values, version 16 builder and version 17 DML mutation per configuration'
                ;;
            D)
                ACTION=soak
                SOAK_ROUNDS=500
                STAGE_TITLE='Stage D: 500 workflow soak rounds per configuration'
                ;;
            E)
                ACTION=stress
                SOAK_ROUNDS=200
                STAGE_TITLE='Stage E: 200 runs of each concurrency and kill check per engine'
                ;;
            *)
                printf 'Stage must be A, B, C, D or E.\n' >&2
                exit 2
                ;;
        esac
    elif [[ "$ACTION" == stress && "$SEEN_OPTIONS" != *" --rounds "* ]]; then
        SOAK_ROUNDS=200
    fi
}

# run_intake replaces this script with the fuzz tool's corpus intake.
# The tool names the output directory after the manifest's suite.
# Globals:
#   INTAKE_SOURCE - Read
#   INTAKE_MANIFEST - Read
#   SEEN_OPTIONS - Read
#   FUZZ_TOOL - Read
#   SEAGULL_ROOT - Read
run_intake() {
    if [[ ! -d "$INTAKE_SOURCE" || ! -f "$INTAKE_MANIFEST" ]]; then
        printf 'intake requires --source DIR and --manifest FILE.\n' >&2
        exit 2
    fi
    if [[ ! "$SEEN_OPTIONS" =~ ^\ (\-\-(source|manifest)\ )+$ ]]; then
        printf 'intake accepts only --source and --manifest.\n' >&2
        exit 2
    fi
    if ! seagull::fuzz::tool; then
        exit 1
    fi
    exec "${FUZZ_TOOL:?}" intake --source "$INTAKE_SOURCE" --manifest "$INTAKE_MANIFEST" --output-root "${SEAGULL_ROOT}/testdata/external"
}

# validate_options checks that each option suits the action and holds a valid value.
# Globals:
#   ACTION - Read
#   INTAKE_SOURCE, INTAKE_MANIFEST - Read
#   TARGET_FILTER, REDUCE_INPUT, RESUME_DIR, CAMPAIGN_STAGE - Read
#   EXPLICIT_TIME, WORKER_OVERRIDE, SOAK_ROUNDS - Read
#   SEEN_OPTIONS - Read
validate_options() {
    if [[ "$ACTION" != intake && ( -n "$INTAKE_SOURCE" || -n "$INTAKE_MANIFEST" ) ]]; then
        printf '%s\n' '--source and --manifest require the intake action.' >&2
        exit 2
    fi
    if [[ "$ACTION" == reduce && ( -z "$TARGET_FILTER" || -z "$REDUCE_INPUT" ) ]]; then
        printf 'reduce requires --target and --input.\n' >&2
        exit 2
    fi
    if [[ -n "$RESUME_DIR" && "$ACTION" != campaign && "$ACTION" != seeds && "$ACTION" != run && -z "$CAMPAIGN_STAGE" ]]; then
        printf '%s\n' '--resume requires the campaign, seeds or run action.' >&2
        exit 2
    fi
    if [[ -n "$RESUME_DIR" && ! -f "$RESUME_DIR/registry.txt" ]]; then
        printf 'No campaign to resume in %s\n' "$RESUME_DIR" >&2
        exit 2
    fi
    if [[ "$ACTION" != reduce && -n "$REDUCE_INPUT" ]]; then
        printf '%s\n' '--input requires the reduce action.' >&2
        exit 2
    fi
    if [[ "$ACTION" == run && -z "$TARGET_FILTER" ]]; then
        printf 'run requires --target. Use list to inspect targets.\n' >&2
        exit 2
    fi
    if [[ "$ACTION" == list || "$ACTION" == seeds || "$ACTION" == soak || "$ACTION" == stress ]]; then
        if [[ "$EXPLICIT_TIME" == true || -n "$WORKER_OVERRIDE" ]]; then
            printf '%s does not accept --time or --workers.\n' "$ACTION" >&2
            exit 2
        fi
    fi
    if [[ "$ACTION" != soak && "$ACTION" != stress && "$SEEN_OPTIONS" == *" --rounds "* ]]; then
        printf '%s\n' '--rounds requires the soak or stress action.' >&2
        exit 2
    fi
    if [[ ! "$SOAK_ROUNDS" =~ ^[1-9][0-9]{0,3}$ ]] || (( SOAK_ROUNDS > 1000 )); then
        printf 'Soak rounds must be between 1 and 1000.\n' >&2
        exit 2
    fi
    if [[ -n "$WORKER_OVERRIDE" && ! "$WORKER_OVERRIDE" =~ ^[1-9][0-9]*$ ]]; then
        printf 'Workers must be a positive integer.\n' >&2
        exit 2
    fi
}

# parse_duration converts --time into seconds and sets the go test timeout.
# Globals:
#   DURATION - Read
#   ACTION - Read
#   SOAK_ROUNDS - Read
#   BUDGET_SECONDS - Set
#   TEST_TIMEOUT - Set
parse_duration() {
    if [[ ! "$DURATION" =~ ^([1-9][0-9]{0,5})(s|m|h)$ ]]; then
        printf 'Time must be a positive integer followed by s, m or h.\n' >&2
        exit 2
    fi
    BUDGET_SECONDS="${BASH_REMATCH[1]}"
    case "${BASH_REMATCH[2]}" in
        m)
            BUDGET_SECONDS=$((BUDGET_SECONDS * 60))
            ;;
        h)
            BUDGET_SECONDS=$((BUDGET_SECONDS * 3600))
            ;;
    esac
    if (( BUDGET_SECONDS > 86400 )); then
        printf 'A target may run for at most 24 hours.\n' >&2
        exit 2
    fi

    TEST_TIMEOUT="$((BUDGET_SECONDS + 1200))s"
    if [[ "$ACTION" == soak ]]; then
        TEST_TIMEOUT="$((SOAK_ROUNDS * 120 + 1200))s"
    fi
    # A kill run makes six killed migrations of up to two minutes each.
    if [[ "$ACTION" == stress ]]; then
        TEST_TIMEOUT="$((SOAK_ROUNDS * 720 + 1200))s"
    fi
}

# run_clean previews or removes disposable managed data, then exits.
# Globals:
#   CLEANUP_SCOPE - Read
#   CLEANUP_APPLY - Read
#   SEEN_OPTIONS - Read
#   FUZZ_MODULES - Set
#   GO - Read
run_clean() {
    if [[ "$CLEANUP_APPLY" != yes && "$CLEANUP_APPLY" != no ]]; then
        printf '%s\n' '--apply requires yes or no.' >&2
        exit 2
    fi
    if [[ "$SEEN_OPTIONS" != " " && ! "$SEEN_OPTIONS" =~ ^\ (\-\-(scope|apply)\ )+$ ]]; then
        printf 'clean accepts only --scope and --apply.\n' >&2
        exit 2
    fi
    FUZZ_MODULES=$("$GO" env GOMODCACHE)
    seagull::fuzz::storage
    seagull::fuzz::clean "$CLEANUP_SCOPE" "$CLEANUP_APPLY"
    exit
}

# reject_cleanup_options refuses cleanup options outside the clean action.
# Globals:
#   SEEN_OPTIONS - Read
reject_cleanup_options() {
    if [[ "$SEEN_OPTIONS" == *" --scope "* || "$SEEN_OPTIONS" == *" --apply "* ]]; then
        printf 'Cleanup options require the clean action.\n' >&2
        exit 2
    fi
}

# select_targets selects the registry entries that match the filters and the action.
# Globals:
#   TARGETS - Read
#   TARGET_FILTER, LANE_FILTER, ENGINE_FILTER, STAGE_TARGETS - Read
#   ACTION - Read
#   WORKER_OVERRIDE - Read
#   SELECTED - Modified with the matching entries
select_targets() {
    local entry
    local name module package function lane engine tags workers prerequisites

    for entry in "${TARGETS[@]}"; do
        IFS='|' read -r name module package function lane engine tags workers prerequisites <<< "$entry"
        if [[ -n "$TARGET_FILTER" && "$name" != "$TARGET_FILTER" ]]; then
            continue
        fi
        if [[ -n "$LANE_FILTER" && "$lane" != "$LANE_FILTER" ]]; then
            continue
        fi
        if [[ -n "$ENGINE_FILTER" && "$engine" != "$ENGINE_FILTER" ]]; then
            continue
        fi
        if [[ -n "$STAGE_TARGETS" && ! "$name" =~ $STAGE_TARGETS ]]; then
            continue
        fi
        if [[ "$ACTION" == soak && "$lane" != soak ]]; then
            continue
        fi
        if [[ "$ACTION" == stress && "$lane" != stress ]]; then
            continue
        fi
        if [[ "$ACTION" == seeds && "$lane" == stress ]]; then
            if [[ -n "$TARGET_FILTER" ]]; then
                printf 'Concurrency and kill targets require the stress action.\n' >&2
                exit 2
            fi
            continue
        fi
        if [[ ( "$lane" == soak || "$lane" == gate || "$lane" == stress ) && ( "$ACTION" == run || "$ACTION" == campaign ) ]]; then
            if [[ -n "$TARGET_FILTER" ]]; then
                case "$lane" in
                    soak)
                        printf 'Workflow targets require the soak action.\n' >&2
                        ;;
                    gate)
                        printf 'Gate targets run only as seeds.\n' >&2
                        ;;
                    *)
                        printf 'Concurrency and kill targets require the stress action.\n' >&2
                        ;;
                esac
                exit 2
            fi
            continue
        fi
        if [[ "$name" == */native-* && -n "$WORKER_OVERRIDE" && "$WORKER_OVERRIDE" != 1 ]]; then
            printf 'Native generated targets require one worker per managed program cache.\n' >&2
            exit 2
        fi
        SELECTED+=("$entry")
    done
    if [[ ${#SELECTED[@]} -eq 0 ]]; then
        printf 'No registered targets match.\n' >&2
        exit 2
    fi
}

# run_reduce replaces this script with the fuzz tool's reducer for one target.
# Globals:
#   SELECTED - Read
#   REDUCE_INPUT - Read
#   FUZZ_MODULES - Set
#   FUZZ_ROOT - Read
#   FUZZ_TOOL - Read
#   SEAGULL_ROOT - Read
#   GO - Read
run_reduce() {
    local name module package function lane engine tags workers prerequisites
    local reduction

    if [[ ${#SELECTED[@]} -ne 1 ]]; then
        printf 'reduce needs exactly one target.\n' >&2
        exit 2
    fi
    if [[ ! -f "$REDUCE_INPUT" ]]; then
        printf 'No input file %s\n' "$REDUCE_INPUT" >&2
        exit 2
    fi
    IFS='|' read -r name module package function lane engine tags workers prerequisites <<< "${SELECTED[0]}"
    FUZZ_MODULES=$("$GO" env GOMODCACHE)
    seagull::fuzz::storage
    reduction="${FUZZ_ROOT:?}/reductions/${name//\//-}-$(date +%Y%m%d-%H%M%S)"
    mkdir -p "$(dirname "$reduction")"
    exec "$FUZZ_TOOL" reduce --go "$GO" --module "${SEAGULL_ROOT}/$module" \
        --package "$package" --function "$function" --tags "$tags" --input "$(realpath "$REDUCE_INPUT")" \
        --output "$reduction"
}

# print_plan prints what the selected targets would run, then exits.
# Globals:
#   STAGE_TITLE - Read
#   SELECTED - Read
#   ACTION - Read
#   SOAK_ROUNDS, DURATION, BUDGET_SECONDS, WORKER_OVERRIDE - Read
#   FUZZ_MIN_FREE_MB, FUZZ_MAX_DISK_MB - Read
# Outputs:
#   Writes the plan table and its totals to stdout
print_plan() {
    local entry mode budget
    local name module package function lane engine tags workers prerequisites
    local mutation_total=0

    if [[ -n "$STAGE_TITLE" ]]; then
        printf '%s.\n' "$STAGE_TITLE"
    fi
    printf '%-9s %-10s %-8s %s\n' MODE BUDGET WORKERS TARGET
    for entry in "${SELECTED[@]}"; do
        IFS='|' read -r name module package function lane engine tags workers prerequisites <<< "$entry"
        case "$ACTION" in
            seeds)
                mode=seeds
                budget=-
                ;;
            soak)
                mode=soak
                budget="${SOAK_ROUNDS}r"
                ;;
            stress)
                mode=stress
                budget="${SOAK_ROUNDS}x"
                ;;
            *)
                mode=mutation
                budget="$DURATION"
                mutation_total=$((mutation_total + BUDGET_SECONDS))
                ;;
        esac
        printf '%-9s %-10s %-8s %s\n' "$mode" "$budget" "${WORKER_OVERRIDE:-$workers}" "$name"
    done
    printf 'Targets: %s, run one at a time.\n' "${#SELECTED[@]}"
    if (( mutation_total != 0 )); then
        printf 'Mutation budget: %s hours, after each target'"'"'s seed gate.\n' "$((mutation_total / 3600))"
    fi
    printf 'Stops when managed storage reaches %s MiB or free space falls below %s MiB.\n' "$FUZZ_MAX_DISK_MB" "$FUZZ_MIN_FREE_MB"
    exit 0
}

# list_targets prints the selected targets, then exits.
# Globals:
#   SELECTED - Read
# Outputs:
#   Writes one row per target to stdout
list_targets() {
    local entry
    local name module package function lane engine tags workers prerequisites

    printf '%-28s %-10s %-15s %-24s %s\n' TARGET LANE ENGINE FUNCTION PREREQUISITES
    for entry in "${SELECTED[@]}"; do
        IFS='|' read -r name module package function lane engine tags workers prerequisites <<< "$entry"
        printf '%-28s %-10s %-15s %-24s %s\n' "$name" "$lane" "$engine" "$function" "$prerequisites"
    done
    exit 0
}

# prepare_storage checks the resource limits and claims the managed workspace.
# Globals:
#   FUZZ_MIN_FREE_MB, FUZZ_MAX_DISK_MB - Read
#   FUZZ_CACHE, FUZZ_MODULES, FUZZ_TEMP - Set
#   GO - Read
#   TMPDIR - Read
prepare_storage() {
    if [[ ! "$FUZZ_MIN_FREE_MB" =~ ^[1-9][0-9]{0,6}$ || ! "$FUZZ_MAX_DISK_MB" =~ ^[1-9][0-9]{0,6}$ ]]; then
        printf 'Resource limits must be positive MiB counts.\n' >&2
        exit 2
    fi
    FUZZ_CACHE=$("$GO" env GOCACHE)
    FUZZ_MODULES=$("$GO" env GOMODCACHE)
    FUZZ_TEMP=$("$GO" env GOTMPDIR)
    FUZZ_TEMP="${FUZZ_TEMP:-${TMPDIR:-/tmp}}"
    seagull::fuzz::space "$FUZZ_MIN_FREE_MB" "$FUZZ_CACHE" "$FUZZ_MODULES" "$FUZZ_TEMP"
    seagull::fuzz::storage
    seagull::fuzz::resource_check
}

# record_campaign creates or resumes the campaign directory and records its inputs.
# A tree without git still runs, and records that its revision is unknown.
# Globals:
#   RESUME_DIR - Read
#   ARTEFACTS - Set
#   FUZZ_ROOT, FUZZ_MIN_FREE_MB, FUZZ_MAX_DISK_MB - Read
#   SELECTED - Read
#   SEAGULL_ROOT - Read
#   GO - Read
# Outputs:
#   Writes the campaign directory to stdout
record_campaign() {
    if [[ -n "$RESUME_DIR" ]]; then
        ARTEFACTS="$(cd "$RESUME_DIR" && pwd -P)"
        printf 'Resuming campaign: %s\n' "$ARTEFACTS"
    else
        ARTEFACTS="$(mktemp -d "${FUZZ_ROOT:?}/runs/campaign.XXXXXXXX")"
    fi
    printf 'Campaign logs: %s\n' "$ARTEFACTS"
    "${GO}" version > "$ARTEFACTS/toolchain.txt"
    if ! git -C "$SEAGULL_ROOT" rev-parse HEAD > "$ARTEFACTS/revision.txt" 2>/dev/null; then
        printf 'unknown\n' > "$ARTEFACTS/revision.txt"
    fi
    if ! git -C "$SEAGULL_ROOT" status --short > "$ARTEFACTS/working-tree.txt" 2>/dev/null; then
        printf 'unknown\n' > "$ARTEFACTS/working-tree.txt"
    fi
    printf '%s\n' "${SELECTED[@]}" > "$ARTEFACTS/registry.txt"
    printf 'minimum_free_mib=%s\nmanaged_stop_mib=%s\nmanaged_root=%s\n' "$FUZZ_MIN_FREE_MB" "$FUZZ_MAX_DISK_MB" "$FUZZ_ROOT" > "$ARTEFACTS/resources.txt"
}

# run_target runs one selected target and records its result and provenance.
# A resumed campaign skips a target that already passed whole with the same provenance.
# Globals:
#   ARTEFACTS - Read
#   ACTION, DURATION, SOAK_ROUNDS, BUDGET_SECONDS, TEST_TIMEOUT, WORKER_OVERRIDE - Read
#   RESUME_DIR, CAMPAIGN_STAGE - Read
#   FUZZ_TOOL - Read
#   FUZZ_ACTIVE_METADATA - Set and exported
#   FUZZ_PIPELINE_PID - Set
#   FUZZ_AUDIT_STATUS - Read
#   SEAGULL_FUZZ_SOAK_ROUNDS - Set and exported
#   FAILURES - Modified when the target does not pass
#   SEAGULL_ROOT, SEAGULL_LIB_DIR, GO - Read
# Arguments:
#   $1 - Registry entry
# Outputs:
#   Writes progress, the tail of a failed log and the result row to stdout
run_target() {
    local entry="$1"
    local name module package function lane engine tags workers prerequisites
    local provenance source_before audit_started audit_seconds mutation_budget count
    local log timing metadata started status passes engine_name budget_completed engine_identity
    local -a provenance_arguments arguments

    IFS='|' read -r name module package function lane engine tags workers prerequisites <<< "$entry"
    provenance="$ARTEFACTS/${name//\//-}-provenance.json"
    provenance_arguments=(--root "$SEAGULL_ROOT" --go "$GO" --target "$name" --module "$module" --package "$package"
        --function "$function" --command "$ACTION" --budget "$DURATION/$SOAK_ROUNDS" --workers "${WORKER_OVERRIDE:-$workers}"
        --file "$provenance")
    if [[ -n "$RESUME_DIR" ]] && "$FUZZ_TOOL" provenance matches "${provenance_arguments[@]}" 2>/dev/null; then
        printf 'Skipping %s: it passed whole with this provenance.\n' "$name"
        return 0
    fi
    source_before=$("$FUZZ_TOOL" provenance fingerprint --root "$SEAGULL_ROOT")
    if ! seagull::fuzz::resource_check; then
        printf '%s\tresource-stopped\n' "$name" >> "$ARTEFACTS/results.tsv"
        exit 1
    fi
    if ! seagull::fuzz::prerequisites "$prerequisites" "$module"; then
        printf '%s\tsetup-failed\n' "$name" >> "$ARTEFACTS/results.tsv"
        exit 1
    fi
    audit_started=$SECONDS
    if ! seagull::fuzz::audit "$engine" "$package" "$function" "$module" "$ARTEFACTS" "$ACTION" "$name" "$tags" "$TEST_TIMEOUT"; then
        printf '%s\t%s\n' "$name" "${FUZZ_AUDIT_STATUS:-seed-audit-failed}" >> "$ARTEFACTS/results.tsv"
        exit 1
    fi
    audit_seconds=$((SECONDS - audit_started))
    if ! seagull::fuzz::resource_check; then
        printf '%s\tresource-stopped\n' "$name" >> "$ARTEFACTS/results.tsv"
        exit 1
    fi

    mutation_budget=0
    count=1
    if [[ "$ACTION" == stress ]]; then
        count="$SOAK_ROUNDS"
    fi
    arguments=(test "-count=$count" -v "-timeout=$TEST_TIMEOUT")
    if [[ -n "$tags" ]]; then
        arguments+=(-tags "$tags")
    fi
    if [[ "$ACTION" == seeds || "$ACTION" == soak || "$ACTION" == stress ]]; then
        arguments+=("-run=^${function}$")
    else
        mutation_budget=$BUDGET_SECONDS
        arguments+=('-run=^$' "-fuzz=^${function}$" "-exec=bash \"$SEAGULL_LIB_DIR/fuzz-exec.sh\"" "-parallel=${WORKER_OVERRIDE:-$workers}" -fuzzminimizetime=30s)
    fi
    arguments+=("$package")
    log="$ARTEFACTS/${name//\//-}.log"
    timing="$ARTEFACTS/${name//\//-}-timing.txt"
    metadata="$ARTEFACTS/${name//\//-}-metadata"
    # A resumed target starts from fresh metadata, so a stale outcome cannot decide its status.
    rm -rf -- "$metadata"
    mkdir "$metadata"
    case "$lane" in
        database|soak)
            ;;
        gate|stress)
            printf 'This check records no engine version.\n' > "$metadata/engine.txt"
            ;;
        *)
            printf 'No database server is used by this target.\n' > "$metadata/engine.txt"
            ;;
    esac

    printf 'Running %s (%s).\n' "$name" "$module"
    printf '%q ' "${GO}" "${arguments[@]}" > "$log"
    printf '\n' >> "$log"
    started=$SECONDS
    export FUZZ_ACTIVE_METADATA="$metadata"
    export SEAGULL_FUZZ_SOAK_ROUNDS=1
    if [[ "$ACTION" == soak ]]; then
        export SEAGULL_FUZZ_SOAK_ROUNDS="$SOAK_ROUNDS"
    fi
    (cd "${SEAGULL_ROOT}/$module" && printf '%s\n' "$BASHPID" > "$metadata/launcher.pid" &&
        export SEAGULL_FUZZ_METADATA_DIR="$metadata" SEAGULL_FUZZ_COORDINATOR_PID="$metadata/coordinator.pid" && exec "$FUZZ_TOOL" command "${GO}" "${arguments[@]}") 2>&1 |
        seagull::fuzz::capture "$log" "$timing" "$started" "$function" "$mutation_budget" "$metadata/coordinator.pid" &
    FUZZ_PIPELINE_PID=$!
    if wait "$FUZZ_PIPELINE_PID"; then
        status=passed
    else
        status=failed
    fi

    if ! grep -q '^target_reached=true$' "$timing"; then
        status=failed
    fi
    if [[ "$ACTION" == run || "$ACTION" == campaign ]] && ! grep -q 'now fuzzing with ' "$log"; then
        printf 'The target never reached mutation.\n' >> "$log"
        status=failed
    fi
    if [[ "$ACTION" == run || "$ACTION" == campaign ]] && ! grep -q '^mutation_budget_completed=true$' "$timing"; then
        printf 'The target did not complete its requested mutation budget.\n' >> "$log"
        status=failed
    fi
    if [[ "$lane" == soak ]] && ! grep -Fq "workflow-soak completed $SEAGULL_FUZZ_SOAK_ROUNDS rounds" "$log"; then
        printf 'The workflow did not complete every requested round.\n' >> "$log"
        status=failed
    fi
    if [[ "$lane" == stress ]]; then
        passes=$(grep -c "^--- PASS: $function " "$log" || true)
        if [[ "$passes" != "$SOAK_ROUNDS" ]] || grep -q "^--- SKIP: $function " "$log"; then
            printf 'The check passed %s of %s requested runs.\n' "$passes" "$SOAK_ROUNDS" >> "$log"
            status=failed
        fi
    fi
    engine_name=$(seagull::fuzz::engine_name "$engine")
    if [[ ( "$lane" == database || "$lane" == soak ) && -z $(find "$metadata" -name "$engine_name-*.json" -print -quit) ]]; then
        printf 'The target recorded no database engine version.\n' >> "$log"
        status=failed
    fi
    printf 'seed_audit_seconds=%s\nwall_seconds=%s\n' "$audit_seconds" "$((SECONDS - started))" >> "$timing"
    if [[ -f "$metadata/outcome.txt" ]]; then
        read -r status < "$metadata/outcome.txt"
    fi

    budget_completed=false
    if [[ "$ACTION" == seeds || "$ACTION" == soak || "$ACTION" == stress ]] || grep -q '^mutation_budget_completed=true$' "$timing"; then
        budget_completed=true
    fi
    engine_identity=$(find "$metadata" -name "*.json" -exec cat {} + 2>/dev/null | sha256sum | cut -d' ' -f1)
    "$FUZZ_TOOL" provenance record "${provenance_arguments[@]}" --status "$status" \
        --budget-completed "$budget_completed" --source-before "$source_before" --engine "$engine_identity"
    if ! "$FUZZ_TOOL" provenance unchanged --file "$provenance" 2>/dev/null; then
        printf 'The source changed while the target ran, so its result is not trusted.\n' >> "$log"
        status=source-changed
    fi

    if [[ "$status" != passed ]]; then
        FAILURES=$((FAILURES + 1))
        tail -n 25 "$log"
    fi
    printf '%s\t%s\t%ss\t%s\n' "$name" "$status" "$((SECONDS - started))" "$log" | tee -a "$ARTEFACTS/results.tsv"
    if [[ "$status" == resource-stopped ]]; then
        exit 1
    fi
    if [[ -n "$CAMPAIGN_STAGE" && "$status" != passed ]]; then
        printf 'Stage %s stopped at %s. Triage the finding, then rerun with --resume %s.\n' "$CAMPAIGN_STAGE" "$name" "$ARTEFACTS" >&2
        exit 1
    fi
}

# main validates the request, then runs the selected targets one at a time.
# Globals:
#   ACTION - Read
#   DRY_RUN - Read
#   SELECTED - Read
#   FAILURES - Read
# Arguments:
#   $@ - Action and options
# Returns:
#   0 if every target passed, 1 otherwise
main() {
    local entry

    load_targets
    parse_arguments "$@"
    validate_action
    apply_stage
    if [[ "$ACTION" == intake ]]; then
        run_intake
    fi
    validate_options
    parse_duration
    if [[ "$ACTION" == clean ]]; then
        run_clean
    fi
    reject_cleanup_options
    select_targets
    if [[ "$ACTION" == reduce ]]; then
        run_reduce
    fi
    if [[ "$DRY_RUN" == yes ]]; then
        print_plan
    fi
    if [[ "$ACTION" == list ]]; then
        list_targets
    fi

    prepare_storage
    record_campaign
    for entry in "${SELECTED[@]}"; do
        run_target "$entry"
    done
    if [[ "$FAILURES" -ne 0 ]]; then
        return 1
    fi
}

main "$@"
