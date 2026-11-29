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

package sqlexec

import (
	"fmt"
	"strings"

	"seagull.sh/seagull/internal/fault"
)

// CheckNames checks a namespace and optional history table, including every derived name
// used to separate migration and seed records.
//
// Takes namespace (string) which prefixes the stored names.
// Takes historyTable (string) which overrides the migration history name when nonempty.
//
// Returns []*fault.FieldError naming Namespace and HistoryTable independently.
func CheckNames(namespace, historyTable string) []*fault.FieldError {
	_, problems := checkedNames(namespace, historyTable)
	return problems
}

// resolveNames derives the persisted names for a backend.
//
// Takes chosen (backendOptions) which holds the explicitly supplied options.
//
// Returns Names with invalid names left at their defaults.
// Returns error wrapping ErrInvalidIdentifier when a name or combination is unsafe.
func resolveNames(chosen backendOptions) (Names, error) {
	namespace, history := DefaultNamespace, ""
	if chosen.namespace != nil {
		namespace = *chosen.namespace
	}
	if chosen.historyTable != nil {
		history = *chosen.historyTable
	}
	names, problems := checkedNames(namespace, history)
	if len(problems) > 0 {
		return names, problems[0]
	}
	return names, nil
}

// checkedNames resolves the same persisted names for config validation and execution.
//
// Takes namespace (string) which prefixes the tables, constraints and locks.
// Takes history (string) which overrides the default history table when nonempty.
//
// Returns Names which contains the accepted choices.
// Returns []*fault.FieldError which lists invalid choices in field order.
func checkedNames(namespace, history string) (Names, []*fault.FieldError) {
	names, namespaceProblem := namespaceNames(namespace)
	var problems []*fault.FieldError
	if namespaceProblem != nil {
		problems = append(problems, namespaceProblem)
	}
	if history == "" {
		return names, problems
	}
	if !safeIdentifierRegex.MatchString(history) {
		return names, append(problems, &fault.FieldError{Field: "HistoryTable", Rule: fmt.Sprintf("%q is not a valid SQL identifier", history), Err: ErrInvalidIdentifier})
	}
	if namespaceProblem != nil {
		return names, problems
	}
	names.History, names.LockKey = history, history
	if problem := tableNameClash(names); problem != nil {
		problems = append(problems, problem)
	}
	return names, problems
}

// namespaceNames checks the prefix and the identifiers derived from it.
//
// Takes namespace (string) which is the requested prefix.
//
// Returns Names which falls back to the default names when validation fails.
// Returns *fault.FieldError which identifies the invalid namespace, or is nil.
func namespaceNames(namespace string) (Names, *fault.FieldError) {
	if !safeIdentifierRegex.MatchString(namespace) {
		return namesFor(DefaultNamespace), &fault.FieldError{Field: "Namespace", Rule: fmt.Sprintf("%q is not a valid SQL identifier", namespace), Err: ErrInvalidIdentifier}
	}
	names := namesFor(namespace)
	for _, derived := range [...]string{names.History, names.Seeds, names.MigrationLockConstraint, names.SeedLockConstraint} {
		if !safeIdentifierRegex.MatchString(derived) {
			return namesFor(DefaultNamespace), &fault.FieldError{Field: "Namespace", Rule: fmt.Sprintf("%q derives an unsafe name %q", namespace, derived), Err: ErrInvalidIdentifier}
		}
	}
	return names, nil
}

// tableNameClash checks whether overriding the history table merges any two sets of
// records. The history name also supplies its progress table's prefix.
//
// Takes names (Names) which holds the complete persisted vocabulary.
//
// Returns *fault.FieldError for the first case-insensitive collision.
func tableNameClash(names Names) *fault.FieldError {
	seen := map[string]string{}
	for role, name := range names.RuntimeTables() {
		folded := strings.ToLower(name)
		if previous, clash := seen[folded]; clash {
			return &fault.FieldError{Field: "HistoryTable", Rule: fmt.Sprintf("%q makes the %s and the %s both %q", names.History, previous, role, name), Err: ErrInvalidIdentifier}
		}
		seen[folded] = role
	}
	return nil
}
