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

package sqltemplate

import (
	"context"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// settingsKeyword opens a ClickHouse output settings list.
	settingsKeyword = "SETTINGS"

	// formatKeyword names the output format between optional settings lists.
	formatKeyword = "FORMAT"
)

// hasNativeJSON decides whether the row-returning command projects a native document.
//
// Takes input (*Input) which holds the query and dialect facts.
//
// Returns bool which is true when the dialect has a native JSON setting and a
// row-returning query's output column holds JSON.
func hasNativeJSON(input *Input) bool {
	if input.Info.NativeJSONSetting == "" {
		return false
	}
	switch query := input.Query; query.Command {
	case sqlmodel.QueryCommandOne, sqlmodel.QueryCommandMany, sqlmodel.QueryCommandStream:
		for index := range query.OutputColumns {
			if sqlmodel.HoldsJSON(&query.OutputColumns[index].SQLType) {
				return true
			}
		}
	default:
		return false
	}
	return false
}

// derivedEnd keeps a result's output settings and format on the outer SELECT when the
// builder places its row selection in a derived table.
//
// Returns int which is the offset at which the derived table ends.
func (b *builder) derivedEnd() int {
	if b.nativeJSON && b.spans.Trailing.Known() {
		return b.placeBefore(b.spans.Trailing)
	}
	return b.statementEnd()
}

// nativeJSONNode marks where drivers can append the setting to an existing SETTINGS list
// or introduce one after pagination. The parser bounds the outermost clauses.
//
// Returns *node which inserts the setting, or nil when the query already assigns it.
func (b *builder) nativeJSONNode() *node {
	name := b.input.Info.NativeJSONSetting
	sql, at := " SETTINGS "+name+" = 1", b.statementEnd()
	if trailing := b.absolute(b.spans.Trailing); trailing.Known() {
		tokens := b.tokensAt(trailing)
		at = b.placeBefore(b.spans.Trailing)
		if hasSettings(tokens) {
			if settingValue(tokens, func(spelling string) bool { return strings.EqualFold(spelling, name) }) != nil {
				return nil
			}
			sql = ", " + name + " = 1"
			at = trailing.End
			if len(tokens) >= 2 && tokens[len(tokens)-2].IsWord(formatKeyword) {
				at = b.lastTokenEndBefore(tokens[len(tokens)-2].Start)
			}
		}
	}
	segment := placeSegment(sqlmodel.SegmentNativeJSON)
	segment.Text = sql
	return &node{segment: segment, span: ast.Span{Start: at, End: at}, priority: priorityClause, children: nil, leaf: true}
}

// hasSettings reports a SETTINGS list at the start of the tail or after FORMAT name.
//
// Takes tokens ([]sqllex.Token) which are the significant tokens of the result tail.
//
// Returns bool which is true when the tail holds a SETTINGS list.
func hasSettings(tokens []sqllex.Token) bool {
	const formatFields = 2
	return len(tokens) > 0 && (tokens[0].IsWord(settingsKeyword) ||
		len(tokens) > formatFields && tokens[0].IsWord(formatKeyword) && tokens[formatFields].IsWord(settingsKeyword))
}

// settingValue finds the last matching top-level assignment in one SETTINGS list.
//
// When lists appear on both sides of FORMAT, ClickHouse uses the earlier list's value.
// The later list can still supply a setting the earlier list omitted.
//
// Takes tokens ([]sqllex.Token) which are the significant tokens of the result tail.
// Takes matches (func(string) bool) which reports whether a setting name is the one
// sought.
//
// Returns []sqllex.Token which holds the tokens after the matching assignment's equals
// sign, or nil when no assignment matches.
func settingValue(tokens []sqllex.Token, matches func(string) bool) []sqllex.Token {
	var value []sqllex.Token
	depth := 0
	start := false
	for index, token := range tokens {
		if depth == 0 && token.IsWord(formatKeyword) && value != nil {
			return value
		}
		if start && index+1 < len(tokens) && tokens[index+1].Raw == "=" && matches(settingName(token)) {
			value = tokens[index+2:]
		}
		switch token.Raw {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		}
		start = depth == 0 && (token.Raw == "," || token.IsWord(settingsKeyword))
	}
	return value
}

// settingName returns the identifier exactly as written, without quote delimiters.
//
// Takes token (sqllex.Token) which is the setting's name token.
//
// Returns string which is the name, or empty when the token is not an identifier.
func settingName(token sqllex.Token) string {
	switch token.Kind {
	case sqllex.KindWord:
		return token.Raw
	case sqllex.KindQuotedIdentifier:
		return token.Raw[1 : len(token.Raw)-1]
	default:
		return ""
	}
}

// NativeJSONSettingEnabled reports whether the last emitted query explicitly enables the
// configured dialect's native JSON wire setting for its outer result.
//
// Takes engine (dialect.Dialect) which parses and analyses the SQL.
// Takes sql (string) which is the emitted query text.
//
// Returns bool which is true when the last statement's result tail assigns the setting a
// literal true value.
func NativeJSONSettingEnabled(ctx context.Context, engine dialect.Dialect, sql string) bool {
	port := dialect.Unwrap(engine)
	if sql == "" || port == nil {
		return false
	}
	info := port.Info()
	if info.NativeJSONSetting == "" {
		return false
	}
	statements, err := port.ParseStatements(ctx, sql)
	if err != nil || len(statements) == 0 {
		return false
	}
	last := statements[len(statements)-1]
	analysis, err := port.AnalyseQuery(ctx, nil, last)
	if err != nil || analysis == nil {
		return false
	}
	tail := analysis.Spans.Trailing
	start, end := last.Location+tail.Start, last.Location+tail.End
	if !tail.Known() || start < 0 || end > len(sql) {
		return false
	}
	tokens := sqllex.SignificantTokens(info.Lexical, sql[start:end])
	value := settingValue(tokens, func(spelling string) bool { return spelling == info.NativeJSONSetting })
	return enabledSettingValue(value)
}

// enabledSettingValue recognises a literal boolean before the next output option.
//
// Takes value ([]sqllex.Token) which holds the tokens after the assignment's equals sign.
//
// Returns bool which is true when the value is a single literal 1 or true.
func enabledSettingValue(value []sqllex.Token) bool {
	if len(value) == 0 || len(value) > 1 && value[1].Raw != "," && !value[1].IsWord(formatKeyword) && !value[1].IsWord(settingsKeyword) {
		return false
	}
	token := value[0]
	return token.Raw == "1" || token.IsWord("true") ||
		token.Kind == sqllex.KindString && (token.Raw == "'1'" || strings.EqualFold(token.Raw, "'true'"))
}

// resultTailTreatment preserves the driver's output setting on the outer row query.
//
// Takes current (*node) which is the node to classify.
//
// Returns treatment which is keep for the native JSON segment and the native treatment
// otherwise.
func resultTailTreatment(current *node) treatment {
	if current.segment.Kind == sqlmodel.SegmentNativeJSON {
		return keep
	}
	return nativeTreatment(current)
}
