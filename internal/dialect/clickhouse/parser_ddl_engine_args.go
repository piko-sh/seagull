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

package clickhouse

import (
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
)

// extractMergeTreeFamilyParams lifts MergeTree-family positional parameters into keys.
//
// When the engine is one of the MergeTree-family forms with positional parameters, each
// parameter is lifted into a dedicated EngineSpecific key. The recognised forms are
// ReplacingMergeTree(ver_col [, is_deleted_col]), CollapsingMergeTree(sign),
// VersionedCollapsingMergeTree(sign, version), SummingMergeTree([(col, col, ...)]),
// ReplicatedMergeTree(zoo_path, replica_name), and ReplicatedReplacingMergeTree(zoo_path,
// replica_name [, version_column]). Leading `=` whitespace and any case variant of the
// engine name are tolerated. Engines outside this set are left alone. The caller's
// catch-all ENGINE key still carries the full text.
//
// Takes mutation (*ast.RelationStorage) which receives the engine properties.
// Takes engineText (string) which is the captured engine clause text.
func extractMergeTreeFamilyParams(mutation *ast.RelationStorage, engineText string) {
	name, arguments := splitEngineNameAndArgs(engineText)
	if handler, found := mergeTreeFamilyHandlers[strings.ToLower(name)]; found {
		handler(mutation, name, arguments)
	}
}

// applyReplacingMergeTreeArgs records the version column and optional deletion flag
// column for ReplacingMergeTree.
//
// Takes mutation (*ast.RelationStorage) which receives the engine properties.
// Takes arguments ([]string) which are the parsed engine arguments in order.
func applyReplacingMergeTreeArgs(mutation *ast.RelationStorage, _ string, arguments []string) {
	if len(arguments) >= 1 {
		mutation.EngineSpecific[engineKeyMergeTreeVersionColumn] = arguments[0]
	}
	if len(arguments) >= 2 {
		mutation.EngineSpecific[engineKeyMergeTreeIsDeletedColumn] = arguments[1]
	}
}

// applyCollapsingMergeTreeArgs populates the sign column for the CollapsingMergeTree
// engine variant.
//
// Takes mutation (*ast.RelationStorage) which receives the engine properties.
// Takes arguments ([]string) which are the parsed engine arguments in order.
func applyCollapsingMergeTreeArgs(mutation *ast.RelationStorage, _ string, arguments []string) {
	if len(arguments) >= 1 {
		mutation.EngineSpecific[engineKeyMergeTreeSignColumn] = arguments[0]
	}
}

// applyVersionedCollapsingMergeTreeArgs captures both the sign and version columns of
// VersionedCollapsingMergeTree.
//
// Takes mutation (*ast.RelationStorage) which receives the engine properties.
// Takes arguments ([]string) which are the parsed engine arguments in order.
func applyVersionedCollapsingMergeTreeArgs(mutation *ast.RelationStorage, _ string, arguments []string) {
	if len(arguments) >= 1 {
		mutation.EngineSpecific[engineKeyMergeTreeSignColumn] = arguments[0]
	}
	if len(arguments) >= 2 {
		mutation.EngineSpecific[engineKeyMergeTreeVersionColumn] = arguments[1]
	}
}

// applySummingMergeTreeArgs joins the SummingMergeTree column list into a single
// comma-separated string for the EngineSpecific key.
//
// Takes mutation (*ast.RelationStorage) which receives the engine properties.
// Takes arguments ([]string) which are the parsed engine arguments in order.
func applySummingMergeTreeArgs(mutation *ast.RelationStorage, _ string, arguments []string) {
	if len(arguments) > 0 {
		mutation.EngineSpecific[engineKeyMergeTreeSummingColumns] = strings.Join(arguments, ", ")
	}
}

// applyReplicatedMergeTreeArgs captures the Keeper / ZooKeeper path plus replica name of
// ReplicatedMergeTree.
//
// Takes mutation (*ast.RelationStorage) which receives the engine properties.
// Takes arguments ([]string) which are the parsed engine arguments in order.
func applyReplicatedMergeTreeArgs(mutation *ast.RelationStorage, _ string, arguments []string) {
	if len(arguments) >= 1 {
		mutation.EngineSpecific[engineKeyMergeTreeZooPath] = arguments[0]
	}
	if len(arguments) >= 2 {
		mutation.EngineSpecific[engineKeyMergeTreeReplicaName] = arguments[1]
	}
}

// applyReplicatedReplacingMergeTreeArgs captures the Keeper / ZooKeeper path plus replica
// name and the optional version column of ReplicatedReplacingMergeTree.
//
// Takes mutation (*ast.RelationStorage) which receives the engine properties.
// Takes arguments ([]string) which are the parsed engine arguments in order.
func applyReplicatedReplacingMergeTreeArgs(mutation *ast.RelationStorage, _ string, arguments []string) {
	applyReplicatedMergeTreeArgs(mutation, "", arguments)
	const replicatedReplacingVersionIndex = 2
	if len(arguments) >= replicatedReplacingVersionIndex+1 {
		mutation.EngineSpecific[engineKeyMergeTreeVersionColumn] = arguments[replicatedReplacingVersionIndex]
	}
}

// splitEngineNameAndArgs decomposes an engine clause text into its name and arguments.
//
// A text such as `ReplacingMergeTree(version, is_deleted)` yields the name plus the
// trimmed positional argument list. The argument splitter is paren-aware so nested
// expressions (`(col, func(a, b))`) do not split on internal commas.
//
// Takes engineText (string) which is the captured engine clause text.
//
// Returns string which is the bare engine name.
// Returns []string which are the positional arguments, or nil when the engine has no
// parameter parens (for example `Log`).
func splitEngineNameAndArgs(engineText string) (string, []string) {
	trimmed := strings.TrimSpace(engineText)
	openIndex := indexOutsideQuotes(trimmed, '(')
	if openIndex < 0 {
		return trimmed, nil
	}
	name := strings.TrimSpace(trimmed[:openIndex])
	closeIndex := lastIndexOutsideQuotes(trimmed, ')')
	if closeIndex <= openIndex {
		return name, nil
	}
	body := trimmed[openIndex+1 : closeIndex]
	arguments := splitTopLevelArguments(body)
	return name, arguments
}

// indexOutsideQuotes returns the index of the first occurrence of target that lies
// outside a single-quoted string literal, or -1 when no such occurrence exists. Backslash
// escapes inside a literal are respected so an escaped quote does not prematurely close
// the string.
//
// Takes text (string) which is the text to scan.
// Takes target (byte) which is the character to locate.
//
// Returns int which is the byte index of the first unquoted target, or -1.
func indexOutsideQuotes(text string, target byte) int {
	inString := false
	for index := 0; index < len(text); index++ {
		character := text[index]
		if inString {
			switch character {
			case '\\':
				index++
			case '\'':
				inString = false
			}
			continue
		}
		if character == '\'' {
			inString = true
			continue
		}
		if character == target {
			return index
		}
	}
	return -1
}

// lastIndexOutsideQuotes returns the index of the last occurrence of target that lies
// outside a single-quoted string literal, or -1 when no such occurrence exists. Backslash
// escapes inside a literal are respected so an escaped quote does not prematurely close
// the string.
//
// Takes text (string) which is the text to scan.
// Takes target (byte) which is the character to locate.
//
// Returns int which is the byte index of the last unquoted target, or -1.
func lastIndexOutsideQuotes(text string, target byte) int {
	inString := false
	found := -1
	for index := 0; index < len(text); index++ {
		character := text[index]
		if inString {
			switch character {
			case '\\':
				index++
			case '\'':
				inString = false
			}
			continue
		}
		if character == '\'' {
			inString = true
			continue
		}
		if character == target {
			found = index
		}
	}
	return found
}

// splitTopLevelArguments splits a comma-separated argument list at the top level.
//
// Nested parens and single-quoted string literals are honoured. Each returned argument is
// whitespace-trimmed. Empty entries are dropped. A comma or paren inside a single-quoted
// literal (with backslash escapes respected) is part of the literal rather than a
// delimiter.
//
// Takes body (string) which is the comma-separated argument text.
//
// Returns []string which are the trimmed top-level arguments.
func splitTopLevelArguments(body string) []string {
	var arguments []string
	var current strings.Builder
	depth := 0
	for index := 0; index < len(body); index++ {
		character := body[index]
		switch {
		case character == '\'':
			index = writeQuotedLiteral(&current, body, index)
		case character == '(':
			depth++
			current.WriteByte(character)
		case character == ')':
			depth--
			current.WriteByte(character)
		case character == ',' && depth == 0:
			if trimmed := strings.TrimSpace(current.String()); trimmed != "" {
				arguments = append(arguments, trimmed)
			}
			current.Reset()
		default:
			current.WriteByte(character)
		}
	}
	if trimmed := strings.TrimSpace(current.String()); trimmed != "" {
		arguments = append(arguments, trimmed)
	}
	return arguments
}

// writeQuotedLiteral copies the single-quoted literal that begins at the opening quote at
// start into builder, honouring backslash escapes, and returns the index of its closing
// quote so the caller's loop increment advances past the whole literal. An unterminated
// literal consumes to the end of input.
//
// Takes builder (*strings.Builder) which receives the copied literal bytes.
// Takes body (string) which is the text being scanned.
// Takes start (int) which is the index of the opening single quote.
//
// Returns int which is the index of the closing quote, or the final index on no close.
func writeQuotedLiteral(builder *strings.Builder, body string, start int) int {
	builder.WriteByte(body[start])
	for index := start + 1; index < len(body); index++ {
		character := body[index]
		builder.WriteByte(character)
		switch character {
		case '\\':
			if index+1 < len(body) {
				index++
				builder.WriteByte(body[index])
			}
		case '\'':
			return index
		}
	}
	return len(body) - 1
}
