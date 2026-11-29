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

package fuzzcli

import (
	"seagull.sh/seagull/internal/testkit/fuzzcase"
	"seagull.sh/seagull/internal/testkit/fuzzversions"
)

// workflowHeader precedes optional choices and project bytes.
const workflowHeader = 3

// workflowEngines is persisted in the order used by the original CLI corpus.
var workflowEngines = []string{"postgres", "sqlite", "mysql", "mariadb", "duckdb", "clickhouse", "cockroachdb", "timescaledb"}

// WorkflowInput selects a generated CLI project, operation and generation options.
type WorkflowInput struct {
	// Engine names the engine for the generated project.
	Engine string

	// Operation selects the CLI command to exercise.
	Operation int

	// Choices encodes the workflow options.
	Choices byte
}

// WorkflowSeeds covers each CLI operation and engine with its three option choices.
//
// Returns [][]byte which holds the encoded workflows.
func WorkflowSeeds(_ string) [][]byte {
	const operations = 12
	choiceSeeds := []byte{0, 1, 2}
	seeds := make([][]byte, 0, len(choiceSeeds)*operations*len(workflowEngines))
	for engine := range workflowEngines {
		for operation := range operations {
			for _, choices := range choiceSeeds {
				seeds = append(seeds, []byte{fuzzversions.CLIWorkflow, byte(engine), byte(operation), choices})
			}
		}
	}
	return seeds
}

// DecodeWorkflow reads the existing CLI project input without opening its workspace.
//
// Takes data ([]byte) which holds the encoded input.
//
// Returns WorkflowInput which holds the decoded project choices.
// Returns bool which reports whether data has a valid header.
func DecodeWorkflow(_ string, data []byte) (WorkflowInput, bool) {
	if len(data) < workflowHeader || len(data) > fuzzcase.ScenarioMaxBytes || data[0] != fuzzversions.CLIWorkflow {
		return WorkflowInput{}, false
	}
	var choices byte
	if len(data) > workflowHeader {
		choices = data[workflowHeader]
	}
	return WorkflowInput{Engine: workflowEngines[int(data[1])%len(workflowEngines)], Operation: int(data[2]), Choices: choices}, true
}
