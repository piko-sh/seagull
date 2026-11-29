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

package postgres

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// identifierBytes is the stored identifier limit in the supported PostgreSQL builds.
const identifierBytes = 63

// clipIdentifier keeps complete characters within the identifier's byte limit.
//
// Takes name (string) which is the identifier to clip.
// Takes limit (int) which is the maximum length in bytes.
//
// Returns string which is the longest prefix of whole UTF-8 characters within limit.
func clipIdentifier(name string, limit int) string {
	if len(name) <= limit {
		return name
	}
	for !utf8.RuneStart(name[limit]) {
		limit--
	}
	return name[:limit]
}

// TypeArrayName returns the candidate at attempt for an implicit array in the element's
// namespace. PostgreSQL suffixes a collision, while CockroachDB prefixes another
// underscore.
//
// Takes element (string) which is the element type's name.
// Takes attempt (int) which counts the collisions already met, from zero.
//
// Returns string which is the candidate array name, or empty when CockroachDB creates no
// implicit array for the element.
func (engine *Dialect) TypeArrayName(element string, attempt int) string {
	if engine.info.DDL.ProtectsEnumArrayNames {
		return strings.Repeat(nameSeparator, attempt+1) + element
	}
	if engine.settings.CockroachDBClauses {
		return ""
	}
	suffix := ""
	if attempt > 0 {
		suffix = nameSeparator + strconv.Itoa(attempt)
	}
	return nameSeparator + clipIdentifier(element, identifierBytes-1-len(suffix)) + suffix
}

// TypeArrayElement returns the possible element name of an ordinary implicit array. A
// displaced or truncated spelling is resolved by the recorded owner instead.
//
// Takes name (string) which is the array type's name.
//
// Returns string which is the element name, or empty when the name does not follow the
// ordinary implicit array spelling.
func (engine *Dialect) TypeArrayElement(name string) string {
	if !engine.info.DDL.ProtectsEnumArrayNames && (engine.settings.CockroachDBClauses || len(name) > identifierBytes) {
		return ""
	}
	element, ok := strings.CutPrefix(name, nameSeparator)
	if !ok {
		return ""
	}
	return element
}

// defaultMultirangeName derives the first candidate before checking the namespace.
//
// Takes name (string) which is the range type's name.
//
// Returns string which replaces the first "range" with "multirange", or appends
// "_multirange", clipped to the identifier limit.
func defaultMultirangeName(name string) string {
	if strings.Contains(name, "range") {
		return clipIdentifier(strings.Replace(name, "range", "multirange", 1), identifierBytes)
	}
	const suffix = "_multirange"
	return clipIdentifier(name, identifierBytes-len(suffix)) + suffix
}

// parseCreateRange reads the supplied type identities. Additional operator classes and
// functions require a live catalogue to establish their validity.
//
// Takes engine (*Dialect) which resolves the subtype.
// Takes schema (string) which is the range type's schema, or empty.
// Takes name (string) which is the range type's name.
//
// Returns *ast.SchemaChange which creates the range, or nil when an option cannot be
// replayed locally and the option list is skipped.
// Returns error when CockroachDB rules apply or the option list is malformed.
func (p *parser) parseCreateRange(engine *Dialect, schema, name string) (*ast.SchemaChange, error) {
	if p.CockroachDBClauses {
		return nil, p.syntaxError("range type declarations are unsupported")
	}
	start := p.Position
	p.Advance()
	op := &ast.CreateRange{
		Type:      sqlmodel.TableName{Schema: schema, Name: clipIdentifier(name, identifierBytes)},
		Companion: sqlmodel.TableName{}, Subtype: sqlmodel.SQLType{}, DefaultCompanion: false,
	}
	for {
		known, err := p.rangeOption(engine, op)
		if err != nil {
			return nil, err
		}
		if !known {
			p.Position = start
			return nil, p.requireSkipParenthesised()
		}
		if p.Current().Kind != tokenComma {
			break
		}
		p.Advance()
	}
	if p.Current().Kind != tokenRightParen {
		return nil, p.syntaxError("expected ')' after range options")
	}
	p.Advance()
	if op.Subtype.EngineName == "" {
		return nil, p.syntaxError("range type requires a subtype")
	}
	if op.Companion.Name == "" {
		op.DefaultCompanion = true
		op.Companion.Name = defaultMultirangeName(op.Type.Name)
	}
	return ast.NewSchemaChange(op), nil
}

// rangeOption reads a subtype or multirange name that local replay can resolve.
//
// Takes engine (*Dialect) which resolves the subtype.
// Takes op (*ast.CreateRange) which receives the option's value.
//
// Returns bool which is true when the option was read and local replay can resolve it.
// Returns error when the option is repeated or its value is malformed.
func (p *parser) rangeOption(engine *Dialect, op *ast.CreateRange) (bool, error) {
	switch {
	case p.MatchKeyword("SUBTYPE"):
		if p.Current().Value != "=" || op.Subtype.EngineName != "" {
			return false, p.syntaxError("expected a single range subtype")
		}
		p.Advance()
		if p.Current().Kind != tokenIdentifier {
			return false, p.syntaxError("expected a range subtype name")
		}
		subtype, dimensions := p.parseColumnType(engine)
		op.Subtype = subtype
		return dimensions == 0, nil
	case p.MatchKeyword("MULTIRANGE_TYPE_NAME"):
		if p.Current().Value != "=" || op.Companion.Name != "" {
			return false, p.syntaxError("expected a single multirange type name")
		}
		p.Advance()
		parts, err := p.writtenQualifiedName()
		if err != nil || parts.Len() == dialectkit.CatalogueRelationParts {
			return false, err
		}
		schema, name := parts.LocalPair()
		op.Companion = sqlmodel.TableName{Schema: schema, Name: clipIdentifier(name, identifierBytes)}
		return true, nil
	default:
		return false, nil
	}
}
