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

# hack/test/fuzz-runner-test.sh - Test the fuzz tool and the fuzz runner
#
# Tests the fuzz tool's packages, then exercises the runner's argument checks,
# failure handling, resource limits, interruption, cleanup and stage plans
# against a stub Go command, without starting databases.
#
# Usage:
#   ./hack/test/fuzz-runner-test.sh
#
# Exit codes:
#   0 - Every check passed
#   1 - A check failed

# Repository holding this script, resolved before init.sh changes directory.
REPOSITORY="$(cd "$(dirname "$0")/../.." && pwd)"
readonly REPOSITORY

# The fuzz runner under test, resolved before init.sh changes directory.
RUNNER="$(cd "$(dirname "$0")" && pwd)/fuzz.sh"
readonly RUNNER

# shellcheck source=../lib/init.sh
source "$(dirname "$0")/../lib/init.sh"

# Temporary fixture directory holding the stub Go command and every campaign.
FIXTURE=""

# remove_fixture deletes the temporary fixture directory.
# Globals:
#   FIXTURE - Read
remove_fixture() {
    rm -rf "$FIXTURE"
}

# test_tool_packages runs the fuzz tool's Go tests.
# Globals:
#   REPOSITORY - Read
#   GO - Read
test_tool_packages() {
    (cd "$REPOSITORY" && "${GO}" test -count=1 ./cmd/internal/fuzztool/...)
}

# create_fixture builds the fuzz tool into a temporary fixture and points the runner at it.
# The runner uses this build, since GO becomes a stub.
# Globals:
#   FIXTURE - Set
#   REPOSITORY - Read
#   GO - Read, then set to the stub and exported
#   SEAGULL_FUZZ_TOOL, SEAGULL_RUNNER_FIXTURE, SEAGULL_FUZZ_ROOT, TMPDIR - Set and exported
create_fixture() {
    FIXTURE=$(mktemp -d "${TMPDIR:-/tmp}/seagull-runner-test.XXXXXXXX")
    trap remove_fixture EXIT
    mkdir "$FIXTURE/cache" "$FIXTURE/modules" "$FIXTURE/artefacts"
    (cd "$REPOSITORY" && "${GO}" build -o "$FIXTURE/fuzztool" ./cmd/internal/fuzztool)
    export SEAGULL_FUZZ_TOOL="$FIXTURE/fuzztool"
    export SEAGULL_RUNNER_FIXTURE="$FIXTURE"
    export SEAGULL_FUZZ_ROOT="$FIXTURE/managed"
    export TMPDIR="$FIXTURE/artefacts"
    export GO="$FIXTURE/go"
    write_go_stub
    chmod +x "$GO"
}

# write_go_stub writes the stub Go command that imitates each runner mode.
# SEAGULL_RUNNER_MODE selects the failure the stub imitates.
# Globals:
#   GO - Read, the stub's path
write_go_stub() {
cat > "$GO" <<'STUB'
#!/bin/bash
set -eu
case "$1" in
    version) printf 'go version fixture\n'; exit ;;
    env)
        case "$2" in
            -json) printf '{"GOOS": "fixture", "GOARCH": "fixture"}\n' ;;
            GOCACHE) printf '%s/cache\n' "$SEAGULL_RUNNER_FIXTURE" ;;
            GOMODCACHE) printf '%s/modules\n' "$SEAGULL_RUNNER_FIXTURE" ;;
            GOTMPDIR) printf '%s\n' "$TMPDIR" ;;
            CGO_ENABLED) printf '0\n' ;;
            CC) printf 'cc\n' ;;
        esac
        exit ;;
esac
printf '%s\n' "$*" >> "$SEAGULL_RUNNER_FIXTURE/commands"
if [[ "${SEAGULL_RUNNER_MODE:-}" == fail ]]; then exit 1; fi
if [[ "${SEAGULL_RUNNER_MODE:-}" == empty ]]; then printf 'no tests to run\n'; exit; fi
if [[ "$*" == *TestFuzzCorpusAudit* ]]; then printf 'structured coverage for sqlite\n'; exit; fi
if [[ "${SEAGULL_RUNNER_MODE:-}" == audit-resource && "$*" != *'-fuzz='* ]]; then
    dd if=/dev/zero of="$SEAGULL_FUZZ_ROOT/oversized" bs=1024 count=2048 2>/dev/null
    sleep 20
fi
if [[ "$*" == *TestMigrationKill* || "$*" == *TestConcurrentMigrators* ]]; then
    check=TestMigrationKill
    [[ "$*" != *TestConcurrentMigrators* ]] || check=TestConcurrentMigrators
    runs=$(sed -n 's/.*-count=\([0-9]*\).*/\1/p' <<< "$*")
    [[ "${SEAGULL_RUNNER_MODE:-}" != stress-short ]] || runs=$((runs - 1))
    for ((run=0; run<runs; run++)); do
        printf '=== RUN   %s\n' "$check"
        if [[ "${SEAGULL_RUNNER_MODE:-}" == stress-skip ]]; then printf -- '--- SKIP: %s (0.00s)\n' "$check"; continue; fi
        printf -- '--- PASS: %s (0.01s)\n' "$check"
    done
    printf 'PASS\n'
    exit
fi
if [[ "$*" == *TestGoldenNullSweep* || "$*" == *TestFunctionSpecAudit* ]]; then
    printf '=== RUN   %s\n' "$(sed -n 's/.*-run=^\([A-Za-z]*\)\$.*/\1/p' <<< "$*")"
    printf 'PASS\n'
    exit
fi
if [[ "$*" == *TestFuzzWorkflowSoak* ]]; then
    printf '=== RUN   TestFuzzWorkflowSoak\n'
    printf '{"Engine":"sqlite","Version":"fixture","Process":%s}\n' "$$" > "$SEAGULL_FUZZ_METADATA_DIR/sqlite-fixture.json"
    if [[ "${SEAGULL_RUNNER_MODE:-}" != incomplete-soak ]]; then
        printf 'workflow-soak completed %s rounds\n' "$SEAGULL_FUZZ_SOAK_ROUNDS"
    fi
    printf '%s\n' '--- PASS: TestFuzzWorkflowSoak (0.01s)' 'PASS'
    exit
fi
printf '=== RUN   FuzzSplit\n' 
if [[ "$*" == *'-fuzz='* ]]; then
    # Trap the interrupt before publishing the coordinator so the runner cannot race it.
    stopped=false
    trap 'stopped=true' INT
    [[ "$*" != *'-fuzztime='* ]]
    [[ "$*" == *'-exec=bash '* ]]
    printf '%s\n' "$$" > "$SEAGULL_FUZZ_COORDINATOR_PID"
    [[ "${SEAGULL_RUNNER_MODE:-}" != slow ]] || sleep 2
    printf 'fuzz: elapsed: 1s, gathering baseline coverage: 1/1 completed, now fuzzing with 1 workers\n'
    if [[ "${SEAGULL_RUNNER_MODE:-}" == resource ]]; then
        dd if=/dev/zero of="$SEAGULL_FUZZ_ROOT/oversized" bs=1024 count=2048 2>/dev/null
    fi
    if [[ "${SEAGULL_RUNNER_MODE:-}" == mutation-fail ]]; then
        printf '%s\n' '--- FAIL: FuzzSplit (1.00s)' 'FAIL'
        exit 1
    fi
    if [[ "${SEAGULL_RUNNER_MODE:-}" != early ]]; then
        [[ "${SEAGULL_RUNNER_MODE:-}" != partial ]] || printf 'partial output '
        # The wait builtin returns as soon as the trapped interrupt arrives.
        while [[ "$stopped" == false ]]; do sleep 0.1 & wait $! || true; done
        # Reap the last timer so no child outlives the stub and reads as a failed cleanup.
        wait || true
        [[ "${SEAGULL_RUNNER_MODE:-}" != partial ]] || printf 'survives the timer\n'
    fi
fi
printf '%s\n' '--- PASS: FuzzSplit (1.00s)' 'PASS'
if [[ "${SEAGULL_RUNNER_MODE:-}" == cleanup-fail ]]; then
    printf '%s\n' 'cleanup failed' 'FAIL'
    exit 1
fi
STUB
}

# rejects requires the runner to fail the supplied invocation.
# Globals:
#   RUNNER - Read
#   FIXTURE - Read
# Arguments:
#   $@ - Runner arguments
# Outputs:
#   Writes the runner's output to FIXTURE/rejected.log
rejects() {
    if bash "$RUNNER" "$@" > "$FIXTURE/rejected.log" 2>&1; then
        printf 'Runner accepted an invalid or unsuccessful command: %s\n' "$*" >&2
        exit 1
    fi
}

# check_arguments checks the registry, soak rounds and argument validation.
# Globals:
#   RUNNER - Read
#   FIXTURE - Read
check_arguments() {
    local soak_artefacts

    bash "$RUNNER" list > "$FIXTURE/registry"
    [[ $(wc -l < "$FIXTURE/registry") == 271 ]]
    rejects soak --rounds 0
    rejects soak --rounds 1001
    rejects soak --time 1s
    rejects run --target sqlite/workflow-soak
    rejects run --target sqllex/split --rounds 1
    SEAGULL_RUNNER_MODE=incomplete-soak rejects soak --engine sqlite --rounds 3
    bash "$RUNNER" soak --engine sqlite --rounds 3 > "$FIXTURE/soak.log"
    soak_artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/soak.log")
    grep -q 'passed' "$soak_artefacts/results.tsv"
    grep -Fq 'workflow-soak completed 3 rounds' "$soak_artefacts/sqlite-workflow-soak.log"
    rejects run
    rejects seeds --time 1s
    rejects list --workers 2
    rejects run --target absent --time 1s
    rejects run --target sqllex/split --time 0s
    rejects run --target sqllex/split --time 999999h
    rejects run --target sqllex/split --workers 0
    rejects run --target sqlite/native-values --workers 2
    rejects list --lane fast --lane fast
    rejects seeds --target sqlite_cgo/query
    SEAGULL_FUZZ_MIN_FREE_MB=9999999 rejects seeds --target sqllex/split
}

# check_seed_failures checks failed seeds, resumption and the mutation seed gate.
# Globals:
#   RUNNER - Read
#   FIXTURE - Read
check_seed_failures() {
    local failed_campaign artefacts

    SEAGULL_RUNNER_MODE=empty rejects run --target sqllex/split --time 1s
    SEAGULL_RUNNER_MODE=fail rejects seeds --target sqllex/split
    # A resumed campaign reruns its failed target from fresh metadata.
    failed_campaign=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/rejected.log")
    [[ -d "$failed_campaign/sqllex-split-metadata" ]]
    bash "$RUNNER" seeds --target sqllex/split --resume "$failed_campaign" > "$FIXTURE/resumed.log"
    [[ $(tail -n 1 "$failed_campaign/results.tsv" | cut -f2) == passed ]]
    # A failing seed gate stops a mutation run before it mutates.
    SEAGULL_RUNNER_MODE=fail rejects run --target sqllex/split --time 1s
    artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/rejected.log")
    [[ $(cut -f2 "$artefacts/results.tsv") == seed-audit-failed && ! -e "$artefacts/sqllex-split.log" ]]
}

# check_mutation checks mutation failures, timings and partial output.
# Globals:
#   RUNNER - Read
#   FIXTURE - Read
check_mutation() {
    local artefacts setup mutation

    SEAGULL_RUNNER_MODE=early rejects run --target sqllex/split --time 1s
    SEAGULL_RUNNER_MODE=mutation-fail rejects run --target sqllex/split --time 1s
    SEAGULL_RUNNER_MODE=cleanup-fail rejects run --target sqllex/split --time 1s

    SEAGULL_RUNNER_MODE=slow bash "$RUNNER" run --target sqllex/split --time 1s > "$FIXTURE/success.log"
    artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/success.log")
    [[ -s "$artefacts/sqllex-split-seed-audit.log" ]]
    grep -q '^target_reached=true$' "$artefacts/sqllex-split-timing.txt"
    grep -q '^setup_seconds=' "$artefacts/sqllex-split-timing.txt"
    grep -q '^mutation_and_minimisation_seconds=' "$artefacts/sqllex-split-timing.txt"
    grep -q '^mutation_budget_completed=true$' "$artefacts/sqllex-split-timing.txt"
    setup=$(sed -n 's/^setup_seconds=//p' "$artefacts/sqllex-split-timing.txt")
    mutation=$(sed -n 's/^mutation_and_minimisation_seconds=//p' "$artefacts/sqllex-split-timing.txt")
    (( setup >= 2 && mutation >= 1 ))
    grep -q 'passed' "$artefacts/results.tsv"
    SEAGULL_RUNNER_MODE=partial bash "$RUNNER" run --target sqllex/split --time 1s > "$FIXTURE/partial.log"
    artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/partial.log")
    grep -q '^partial output survives the timer$' "$artefacts/sqllex-split.log"
}

# check_storage checks the storage limit, the workspace lock and symlink refusal.
# The storage limit runs start from empty managed roots, so the logs of the earlier
# runs do not count towards the limit.
# Globals:
#   FIXTURE - Read
#   SEAGULL_FUZZ_ROOT - Read
check_storage() {
    local resource_root audit_resource_root artefacts

    resource_root="$FIXTURE/resource-managed"
    SEAGULL_FUZZ_ROOT="$resource_root" SEAGULL_RUNNER_MODE=resource rejects run --target sqllex/split --time 10s --max-disk-mib 2
    artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/rejected.log")
    grep -q 'resource-stopped' "$artefacts/results.tsv"
    [[ ! -d "$resource_root/active" ]]
    rm "$resource_root/oversized"
    mkdir "$SEAGULL_FUZZ_ROOT/active"
    rejects seeds --target sqllex/split
    rmdir "$SEAGULL_FUZZ_ROOT/active"
    ln -s "$FIXTURE/managed" "$FIXTURE/symlink"
    SEAGULL_FUZZ_ROOT="$FIXTURE/symlink" rejects seeds --target sqllex/split
    audit_resource_root="$FIXTURE/audit-resource-managed"
    SEAGULL_FUZZ_ROOT="$audit_resource_root" SEAGULL_RUNNER_MODE=audit-resource rejects run --target sqllex/split --time 1s --max-disk-mib 2
    artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/rejected.log")
    grep -q 'resource-stopped' "$artefacts/results.tsv"
    rm "$audit_resource_root/oversized"
}

# check_interrupt checks that a terminated campaign stops its command and releases its lock.
# Globals:
#   RUNNER - Read
#   FIXTURE - Read
#   SEAGULL_FUZZ_ROOT - Read
check_interrupt() {
    local runner_pid coordinator attempt artefacts child_pid

    bash "$RUNNER" run --target sqllex/split --time 1h > "$FIXTURE/interrupted.log" 2>&1 &
    runner_pid=$!
    coordinator=""
    for ((attempt=0; attempt<200; attempt++)); do
        artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/interrupted.log")
        coordinator="$artefacts/sqllex-split-metadata/coordinator.pid"
        if [[ -s "$coordinator" ]]; then
            break
        fi
        sleep 0.05
    done
    [[ -s "$coordinator" ]]
    read -r child_pid < "$coordinator"
    kill -TERM "$runner_pid"
    if wait "$runner_pid"; then
        printf 'Interrupted campaign passed.\n' >&2
        exit 1
    fi
    [[ ! -d "$SEAGULL_FUZZ_ROOT/active" ]]
    if kill -0 "$child_pid" 2>/dev/null; then
        printf 'Interrupted campaign left its command running.\n' >&2
        exit 1
    fi
    grep -q '^interrupted$' "$artefacts/sqllex-split-metadata/outcome.txt"
}

# check_cleanup checks cleanup previews, scopes, leases and option validation.
# Globals:
#   RUNNER - Read
#   FIXTURE - Read
#   SEAGULL_FUZZ_ROOT - Read
check_cleanup() {
    touch "$SEAGULL_FUZZ_ROOT/programs/disposable" "$SEAGULL_FUZZ_ROOT/cache/disposable" "$SEAGULL_FUZZ_ROOT/tmp/disposable" "$SEAGULL_FUZZ_ROOT/runs/retained-failure"
    bash "$RUNNER" clean --scope all > "$FIXTURE/preview.log"
    [[ -f "$SEAGULL_FUZZ_ROOT/cache/disposable" && -f "$SEAGULL_FUZZ_ROOT/tmp/disposable" ]]
    mkdir "$SEAGULL_FUZZ_ROOT/programs/lease"
    rejects clean --scope cache --apply yes
    rmdir "$SEAGULL_FUZZ_ROOT/programs/lease"
    bash "$RUNNER" clean --scope cache --apply yes > "$FIXTURE/clean-cache.log"
    [[ ! -f "$SEAGULL_FUZZ_ROOT/cache/disposable" && ! -f "$SEAGULL_FUZZ_ROOT/programs/disposable" && -f "$SEAGULL_FUZZ_ROOT/tmp/disposable" ]]
    bash "$RUNNER" clean --scope temporary --apply yes > "$FIXTURE/clean-temporary.log"
    [[ ! -f "$SEAGULL_FUZZ_ROOT/tmp/disposable" && -f "$SEAGULL_FUZZ_ROOT/runs/retained-failure" ]]
    rejects clean --scope missing
    rejects clean --target sqllex/split
    rejects clean --apply maybe
    rejects list --scope all
    printf '{"name": "Bad Name"}\n' > "$FIXTURE/manifest.json"
    rejects intake --source "$FIXTURE/cache" --manifest "$FIXTURE/manifest.json"
}

# check_stages checks stage plans, stage option validation and stage runs.
# Stages print their plan without running anything.
# Globals:
#   RUNNER - Read
#   FIXTURE - Read
check_stages() {
    local stage artefacts

    for stage in A:251 B:220 C:40 D:10 E:19; do
        bash "$RUNNER" campaign --stage "${stage%%:*}" --dry-run yes > "$FIXTURE/stage.log"
        grep -q "^Targets: ${stage##*:}, run one at a time.$" "$FIXTURE/stage.log"
    done
    grep -q '^mutation  1h         1        sqlite/native-typed$' <(bash "$RUNNER" campaign --stage C --dry-run yes)
    grep -q '^stress    200x       1        sqlite/migration-kill$' "$FIXTURE/stage.log"
    if grep -q 'clickhouse/concurrent-migrators' "$FIXTURE/stage.log"; then
        printf 'Stage E runs an unsupported check.\n' >&2
        exit 1
    fi
    rejects campaign --stage F --dry-run yes
    rejects campaign --stage B --time 1s
    rejects campaign --stage D --rounds 3
    rejects seeds --stage A
    rejects campaign --dry-run maybe
    rejects list --dry-run yes
    rejects run --target sqlite/golden-sweep --time 1s
    rejects run --target sqlite/migration-kill --time 1s
    rejects seeds --target sqlite/migration-kill
    rejects campaign --rounds 3 --time 1s
    bash "$RUNNER" campaign --stage A --target sqllex/split > "$FIXTURE/stage-a.log"
    bash "$RUNNER" campaign --stage D --engine sqlite > "$FIXTURE/stage-d.log"
    artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/stage-d.log")
    grep -Fq 'workflow-soak completed 500 rounds' "$artefacts/sqlite-workflow-soak.log"
    SEAGULL_RUNNER_MODE=incomplete-soak rejects campaign --stage D
    grep -q '^Stage D stopped at sqlite/workflow-soak' "$FIXTURE/rejected.log"
}

# check_stress checks stress runs, skipped runs and short runs.
# Globals:
#   RUNNER - Read
#   FIXTURE - Read
check_stress() {
    local artefacts

    bash "$RUNNER" stress --engine sqlite --rounds 3 > "$FIXTURE/stress.log"
    artefacts=$(sed -n 's/^Campaign logs: //p' "$FIXTURE/stress.log")
    [[ $(grep -c passed "$artefacts/results.tsv") == 2 ]]
    SEAGULL_RUNNER_MODE=stress-skip rejects stress --target sqlite/migration-kill --rounds 2
    SEAGULL_RUNNER_MODE=stress-short rejects stress --target sqlite/concurrent-migrators --rounds 2
}

# main tests the fuzz tool, then runs every runner check in order.
# Arguments:
#   $@ - Unused
# Outputs:
#   Writes a confirmation to stdout once every check passes
main() {
    test_tool_packages
    create_fixture
    check_arguments
    check_seed_failures
    check_mutation
    check_storage
    check_interrupt
    check_cleanup
    check_stages
    check_stress

    printf 'Fuzz runner checks passed.\n'
}

main "$@"
