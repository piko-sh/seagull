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

import "seagull.sh/seagull/internal/dialect/ast"

// CatalogueRelationParts is the catalogue, schema and relation in a fully qualified name.
const CatalogueRelationParts = 3

// WrittenName is a view of the identifier tokens and dots in a qualified SQL name.
type WrittenName[K comparable] struct {
	// tokens holds the written name's tokens in source order.
	tokens []Token[K]
}

// ReadQualifiedName reads identifier parts as written, keeping delimiters and byte spans.
// Only the engine chooses how many parts to read or what a part means.
//
// Takes c (*Cursor[K]) which starts on the first name.
// Takes dot (K) which separates adjacent parts.
// Takes read (func() (string, error)) which consumes one identifier under the grammar.
// Takes more (func(int) bool) which allows a dot after the given number of parts.
//
// Returns WrittenName[K] which shares the input tokens.
// Returns error when a required part is missing.
func ReadQualifiedName[K comparable](c *Cursor[K], dot K, read func() (string, error), more func(int) bool) (WrittenName[K], error) {
	first := c.Position
	count := 0
	for {
		if _, err := read(); err != nil {
			return WrittenName[K]{}, err
		}
		count++
		if c.Current().Kind != dot || !more(count) {
			break
		}
		c.Advance()
	}
	return WrittenName[K]{tokens: c.Tokens[first:c.Position:c.Position]}, nil
}

// OneQualifier allows at most one qualifier before the object.
//
// Takes count (int) which is the number of identifier parts read.
//
// Returns bool which is true before the second part.
func OneQualifier(count int) bool { return count < 2 }

// Len returns the number of identifier parts in the name.
//
// Returns int which is zero for an empty name.
func (n WrittenName[K]) Len() int { return (len(n.tokens) + 1) / 2 }

// Part returns an identifier as the dialect tokenised it.
//
// Takes i (int) which is a zero-based index smaller than Len.
//
// Returns Token[K] which carries the raw spelling, decoded name and byte span.
func (n WrittenName[K]) Part(i int) Token[K] { return n.tokens[2*i] }

// Parent returns the qualifiers preceding the final identifier.
//
// Returns WrittenName[K] which shares the same token window.
func (n WrittenName[K]) Parent() WrittenName[K] {
	end := max(0, len(n.tokens)-2)
	return WrittenName[K]{tokens: n.tokens[:end:end]}
}

// LocalPair returns the final object and its immediately preceding qualifier. Callers
// reading more than two parts must account for the earlier qualifiers themselves.
//
// Returns schema (string) which is empty for an unqualified object.
// Returns object (string) which is the final identifier.
func (n WrittenName[K]) LocalPair() (schema, object string) {
	count := n.Len()
	if count > 1 {
		schema = n.Part(count - 2).Value
	}
	return schema, n.Part(count - 1).Value
}

// UnresolvedTypeComment locates a complete type target in a catalogue the schema source
// cannot identify, including any array bounds accepted by the dialect.
//
// Takes source (string) which holds the SQL that owns the token offsets.
// Takes tokens ([]Token[K]) which spell the complete type target.
//
// Returns ast.Warning which spans the target and says its comment was skipped.
func UnresolvedTypeComment[K comparable](source string, tokens []Token[K]) ast.Warning {
	name := SourceBetween(source, tokens, 0, len(tokens))
	return ast.Warning{
		Span:              TokenRangeSpan(tokens, 0, len(tokens)),
		Message:           "the schema source does not identify the catalogue for type " + name + ". Its comment was skipped",
		NullTestParameter: 0,
	}
}

// UnmodelledRelation describes a valid three-part relation in a catalogue that the active
// schema source cannot identify.
type UnmodelledRelation struct {
	// Parts holds the catalogue, schema and relation identifiers as written, in order.
	Parts [CatalogueRelationParts]string

	// Written is the full reference, including its original spacing and quoting.
	Written string

	// Start is the first byte of the reference in its source.
	Start int
}

// Unmodelled records a parsed three-part relation without binding it to a local name.
//
// Takes source (string) which holds the SQL that owns the token offsets.
//
// Returns *UnmodelledRelation which identifies the full reference.
func (n WrittenName[K]) Unmodelled(source string) *UnmodelledRelation {
	return &UnmodelledRelation{Parts: [CatalogueRelationParts]string{n.Part(0).Raw, n.Part(1).Raw, n.Part(2).Raw}, Written: SourceBetween(source, n.tokens, 0, len(n.tokens)), Start: n.Part(0).Start}
}

// Error explains which catalogue the schema source cannot identify.
//
// Returns string which describes the unmodelled relation.
func (e *UnmodelledRelation) Error() string {
	return "the schema source does not identify catalogue " + e.Parts[0] + " for relation " + e.Written
}

// UnmodelledRelationName returns the reference for the diagnostic subject.
//
// Returns string which is the SQL spelling.
func (e *UnmodelledRelation) UnmodelledRelationName() string { return e.Written }

// Location places the diagnostic on the complete qualified reference.
//
// Returns string which is the source text.
// Returns int which is its starting byte offset.
func (e *UnmodelledRelation) Location() (string, int) { return e.Written, e.Start }
