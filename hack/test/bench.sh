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

# hack/test/bench.sh - Run seagull's benchmarks and keep their output for benchstat
#
# Usage:
#   ./hack/test/bench.sh runtime [live[=suites]] [go test flags]  The generated runtime fixtures
#   ./hack/test/bench.sh runtime live-only[=suites] [flags]       The live benchmarks alone
#   ./hack/test/bench.sh generator [go test flags]                The generator benchmarks
#
# The runtime fixtures generate code for every emitter and driver pair and benchmark it
# against mock or in-process drivers (tests/facade/performance_runtime_test.go). "live"
# also runs the live benchmarks of every server suite, or of the comma-separated suites
# named after it, each against its own database server; "live-only" runs those alone.
# The generator benchmarks are those of tests/facade/performance_test.go.
#
# Flags such as -count=6 or -benchtime=1s reach the benchmarks themselves. The output goes
# to stdout and to .cache/bench/<kind>-<timestamp>.txt, ready for benchstat. Setting
# SGL_PERFORMANCE_PROFILE or SGL_LIVE_PROFILE to a directory keeps each target's generated
# package there with CPU and memory profiles.

# shellcheck source=../lib/init.sh
source "$(dirname "$0")/../lib/init.sh"

# Where the benchmark output is kept.
readonly BENCH_DIR="${SEAGULL_ROOT}/.cache/bench"

# The server suites that carry live benchmarks, run one at a time.
readonly LIVE_SUITES=(mysql mariadb clickhouse cockroachdb timescaledb postgres)

# The go test timeout of every benchmark run.
readonly BENCH_TIMEOUT=120m

# Flags for the benchmarks, from the command line.
FLAGS=()

# Live suites to run after the runtime fixtures, from the command line.
LIVE=()

# Whether to run the runtime fixtures, false when only the live suites were asked for.
FIXTURES=true

# parse_args splits the arguments into live suites and benchmark flags.
# Globals:
#   FIXTURES - Modified
#   FLAGS - Modified
#   LIVE - Modified
# Arguments:
#   $@ - Arguments after the command
parse_args() {
    local argument suites
    for argument in "$@"; do
        if [[ "$argument" == live-only* ]]; then
            FIXTURES=false
        fi
        case "$argument" in
            live|live-only)
                LIVE=("${LIVE_SUITES[@]}")
                ;;

            live=*|live-only=*)
                IFS=',' read -r -a suites <<<"${argument#*=}"
                LIVE=("${suites[@]}")
                ;;

            -*)
                FLAGS+=("$argument")
                ;;

            *)
                seagull::log::fatal "Unknown argument: $argument (expected live, live-only, either with =<suites>, or a go test flag)"
                ;;
        esac
    done
}

# output_file prints the file a run's output is kept in, creating its directory.
# Globals:
#   BENCH_DIR - Read
# Arguments:
#   $1 - Kind of run, such as runtime
# Outputs:
#   Writes the file's path to stdout
output_file() {
    seagull::util::ensure_dir "${BENCH_DIR}"
    printf '%s/%s-%s.txt\n' "${BENCH_DIR}" "$1" "$(date +%Y%m%d-%H%M%S)"
}

# bench_fixtures runs the generated runtime fixtures with their benchmarks on.
# Globals:
#   FLAGS - Read
#   SEAGULL_ROOT - Read
bench_fixtures() {
    seagull::log::info "runtime fixtures (tests/facade) ${FLAGS[*]+"${FLAGS[*]}"}"
    (
        cd "${SEAGULL_ROOT}/tests/facade" &&
            SGL_PERFORMANCE_BENCH=1 SGL_PERFORMANCE_BENCH_FLAGS="${FLAGS[*]+"${FLAGS[*]}"}" \
                "${GO}" test -run '^TestGeneratedRuntimePerformance$' -count=1 -timeout="${BENCH_TIMEOUT}"
    )
}

# bench_live runs the live benchmarks of each named server suite, one server at a time.
# Globals:
#   FLAGS - Read
#   LIVE - Read
#   SEAGULL_ROOT - Read
bench_live() {
    local suite
    for suite in "${LIVE[@]}"; do
        if [[ ! -d "${SEAGULL_ROOT}/tests/integration/${suite}" ]]; then
            seagull::log::fatal "No such integration suite: ${suite}"
        fi
        seagull::log::info "live benchmarks (tests/integration/${suite}) ${FLAGS[*]+"${FLAGS[*]}"}"
        (
            cd "${SEAGULL_ROOT}/tests/integration/${suite}" &&
                "${GO}" test -tags integration -run '^$' -bench '^BenchmarkLive$' -timeout="${BENCH_TIMEOUT}" \
                    "${FLAGS[@]+"${FLAGS[@]}"}"
        ) || return 1
    done
}

# bench_runtime runs the runtime fixtures and any live suites, keeping their output.
# Globals:
#   FIXTURES - Read
#   LIVE - Read
bench_runtime() {
    local output
    output="$(output_file runtime)"
    {
        if [[ "$FIXTURES" == true ]]; then
            bench_fixtures
        fi
        if [[ ${#LIVE[@]} -gt 0 ]]; then
            bench_live
        fi
    } | tee "$output"
    seagull::log::success "output kept in $(seagull::util::relative_path "$output")"
}

# bench_generator runs the generator benchmarks, keeping their output.
# Globals:
#   FLAGS - Read
#   SEAGULL_ROOT - Read
bench_generator() {
    local output
    output="$(output_file generator)"
    seagull::log::info "generator benchmarks (tests/facade) ${FLAGS[*]+"${FLAGS[*]}"}"
    (
        cd "${SEAGULL_ROOT}/tests/facade" &&
            "${GO}" test -run '^$' -bench . -benchmem -timeout="${BENCH_TIMEOUT}" "${FLAGS[@]+"${FLAGS[@]}"}"
    ) | tee "$output"
    seagull::log::success "output kept in $(seagull::util::relative_path "$output")"
}

# print_usage displays help information.
print_usage() {
    cat <<USAGE
Usage: $(basename "$0") <command> [arguments]

Commands:
    runtime [live[=suites]] [flags]  Benchmark the generated runtime fixtures, and with live
                                     every server suite's live benchmarks or those named
    runtime live-only[=suites] [flags]
                                     Run only the live benchmarks
    generator [flags]                Benchmark the generator

Flags such as -count=6 or -benchtime=1s reach the benchmarks. Output is also kept in
.cache/bench/.

Examples:
    $(basename "$0") runtime -count=6
    $(basename "$0") runtime live=mysql,postgres -benchtime=2s
    $(basename "$0") runtime live-only=clickhouse -count=6
    $(basename "$0") generator -count=6 -bench=Generate
USAGE
}

# main handles command dispatch.
# Arguments:
#   $1 - Command to execute
#   $@ - Its arguments
main() {
    local command="${1:-help}"
    shift || true

    case "$command" in
        runtime)
            parse_args "$@"
            bench_runtime
            ;;

        generator)
            parse_args "$@"
            if [[ ${#LIVE[@]} -gt 0 ]]; then
                seagull::log::fatal "live applies to the runtime benchmarks only"
            fi
            bench_generator
            ;;

        help|--help|-h)
            print_usage
            ;;

        *)
            seagull::log::error "Unknown command: $command"
            seagull::log::blank
            print_usage
            exit 1
            ;;
    esac
}

main "$@"
