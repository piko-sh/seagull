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

package dialectkit

import (
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// PatternOperand identifies the column on the left of a dialect's pattern operator. Its
// token positions and the parenthesis index refer to the same statement.
type PatternOperand[K comparable] struct {
	// Cursor supplies the statement tokens and the identifier kind.
	Cursor *Cursor[K]

	// Classify marks groups and the dialect's predicate boundaries.
	Classify func(int) TokenClass

	// Opening locates the matching opening parenthesis, or returns -1.
	Opening func(int) int

	// Column reads a column reference ending at a token position.
	Column func(int) *ast.ColumnReference

	// NonColumn reports whether a bare upper-case word is a keyword or a type.
	NonColumn func(string) bool

	// Dot separates the parts of a qualified name.
	Dot K

	// OpenParen follows a function name in a call.
	OpenParen K
}

// PatternParameter locates the pattern operator enclosing a placeholder and reads the
// column matched by its left operand.
//
// Takes position (int) which is the placeholder's token index.
// Takes read (func(int) *ast.ColumnReference) which reads an operator's left operand.
//
// Returns sqlmodel.ParameterContext which is Like in a pattern operand.
// Returns *ast.ColumnReference which names the matched column when identifiable.
func (index *ParenthesisScanIndex) PatternParameter(position int, read func(int) *ast.ColumnReference) (sqlmodel.ParameterContext, *ast.ColumnReference) {
	operator, ok := index.EnclosingLikeOperator(position)
	if !ok {
		return sqlmodel.ParameterContextUnknown, nil
	}
	return sqlmodel.ParameterContextLike, read(operator)
}

// MatchedColumn finds the column supplying the value to match. A complex left operand
// uses its first plausible column reference.
//
// Takes operator (int) which indexes the pattern operator.
//
// Returns *ast.ColumnReference which names the column, or nil when none is identifiable.
func (p PatternOperand[K]) MatchedColumn(operator int) *ast.ColumnReference {
	column := operator - 1
	if column >= 0 && p.Cursor.Tokens[column].IsKeyword(p.Cursor.WordKind, "NOT") {
		column--
	}
	if ref := p.Column(column); ref != nil && !KeywordColumn(ref, p.NonColumn) {
		return ref
	}
	for i := p.start(operator); i < operator; i++ {
		if p.columnCandidate(i) {
			return p.Column(i)
		}
	}
	return nil
}

// start walks back to the boundary of the left operand, skipping nested expressions.
//
// Takes operator (int) which is the index of the pattern operator.
//
// Returns int which is the first token that could belong to the operand.
func (p PatternOperand[K]) start(operator int) int {
	for i := operator - 1; i >= 0; i-- {
		switch p.Classify(i) {
		case TokenClassRightParen:
			i = p.Opening(i)
			if i < 0 {
				return 0
			}
		case TokenClassBoundary, TokenClassLeftParen:
			return i + 1
		case TokenClassOther, TokenClassPattern:
		}
	}
	return 0
}

// columnCandidate recognises a bare or qualified column in a complex operand.
//
// Takes i (int) which indexes a token inside the operand.
//
// Returns bool which reports whether the token could name an operand column.
func (p PatternOperand[K]) columnCandidate(i int) bool {
	tokens, word := p.Cursor.Tokens, p.Cursor.WordKind
	if tokens[i].Kind != word || (i+1 < len(tokens) && tokens[i+1].Kind == p.OpenParen) {
		return false
	}
	if i >= 2 && tokens[i-1].Kind == p.Dot && tokens[i-2].Kind == word {
		return true
	}
	if (i+1 < len(tokens) && tokens[i+1].Kind == p.Dot) || (i > 0 && tokens[i-1].IsKeyword(word, "AS")) {
		return false
	}
	return !p.NonColumn(tokens[i].Keyword(word))
}

// KeywordColumn reports whether an unqualified reference names a dialect keyword.
//
// Takes ref (*ast.ColumnReference) which is the candidate column.
// Takes nonColumn (func(string) bool) which classifies an upper-case bare word.
//
// Returns bool which is true for an unqualified non-column word.
func KeywordColumn(ref *ast.ColumnReference, nonColumn func(string) bool) bool {
	return ref != nil && ref.TableAlias == "" && nonColumn(strings.ToUpper(ref.ColumnName))
}
