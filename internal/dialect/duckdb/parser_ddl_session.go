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

package duckdb

import (
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
)

// classifySessionPath selects only settings that affect migration name resolution.
//
// Takes tokens ([]token) which holds the statement tokens.
//
// Returns statementKind which identifies a search path statement or an unmodelled
// setting.
func classifySessionPath(tokens []token) statementKind {
	index := 1
	if len(tokens) <= index {
		return statementKindUnknown
	}
	verb := tokens[0].Keyword(tokenIdentifier)
	if verb == "SET" || verb == "RESET" {
		switch tokens[index].Keyword(tokenIdentifier) {
		case "SESSION", "LOCAL", "GLOBAL":
			index++
		}
	}
	if index >= len(tokens) || tokens[index].Kind != tokenIdentifier {
		return statementKindUnknown
	}
	setting := tokens[index]
	if verb == "RESET" && setting.IsKeyword(tokenIdentifier, "ALL") {
		return statementKindSessionPath
	}
	if !strings.EqualFold(setting.Value, "search_path") && !strings.EqualFold(setting.Value, keywordSCHEMA) {
		return statementKindUnknown
	}
	if verb == "PRAGMA" && (index+1 >= len(tokens) || tokens[index+1].Value != "=") {
		return statementKindUnknown
	}
	return statementKindSessionPath
}

// parseSessionPath reads migration SET, RESET, USE and PRAGMA schema selections. A
// literal search_path is a single setting value even when it names several schemas.
//
// Returns *ast.SchemaChange which sets or resets the session path.
// Returns error when the setting has invalid syntax or scope.
func (p *parser) parseSessionPath() (*ast.SchemaChange, error) {
	verb := p.Advance().Keyword(tokenIdentifier)
	if verb == "USE" {
		return p.parseUsePath()
	}
	if p.IsKeyword("LOCAL", "GLOBAL") {
		return nil, p.syntaxErrorAt("DuckDB cannot set the schema search path at LOCAL or GLOBAL scope")
	}
	p.MatchKeyword("SESSION")
	if verb == "RESET" {
		if p.IsKeyword("ALL") {
			return nil, p.syntaxErrorAt("DuckDB RESET requires one setting")
		}
		p.Advance()
		return ast.NewSchemaChange(&ast.ResetSearchPath{}), nil
	}
	single := strings.EqualFold(p.Advance().Value, keywordSCHEMA)
	if !p.MatchKeyword("TO") {
		if p.Current().Kind != tokenOperator || p.Current().Value != "=" {
			return nil, p.syntaxErrorAt("expected = or TO before the schema search path")
		}
		p.Advance()
	}
	if p.MatchKeyword(keywordDEFAULT) {
		return ast.NewSchemaChange(&ast.ResetSearchPath{}), nil
	}
	return p.readSessionPathValue(single)
}

// parseUsePath reads the schema or catalogue-qualified schema named after USE.
//
// Returns *ast.SchemaChange which selects the schema or records an unresolved catalogue.
// Returns error when a required name is missing.
func (p *parser) parseUsePath() (*ast.SchemaChange, error) {
	name := p.Current()
	if name.Kind != tokenIdentifier {
		return nil, p.syntaxErrorAt("expected a schema or catalogue name after USE")
	}
	p.Advance()
	if p.Current().Kind == tokenDot {
		first := p.Position - 1
		p.Advance()
		if p.Current().Kind != tokenIdentifier {
			return nil, p.syntaxErrorAt("expected a schema name after the catalogue")
		}
		p.Advance()
		return p.unresolvedSessionPath(first), nil
	}
	return localSessionPath([]string{name.Value}), nil
}

// readSessionPathValue decodes one literal setting and leaves computed values unresolved.
//
// Takes single (bool) which selects the one-entry schema setting.
//
// Returns *ast.SchemaChange which records the session path.
// Returns error when the setting cannot contain the given literal.
func (p *parser) readSessionPathValue(single bool) (*ast.SchemaChange, error) {
	first := p.Position
	value := p.Current()
	if p.AtEnd() || value.Kind == tokenSemicolon {
		return nil, p.syntaxErrorAt("expected a schema search path")
	}
	next := p.Peek().Kind
	if next == tokenComma {
		p.Advance()
		return nil, p.syntaxErrorAt("DuckDB SET takes one setting value")
	}
	if (value.Kind != tokenIdentifier && value.Kind != tokenString) || (next != tokenEOF && next != tokenSemicolon) {
		p.parseExpression()
		return p.unresolvedSessionPath(first), nil
	}
	p.Advance()
	return p.literalSessionPath(value.Value, first, single)
}

// literalSessionPath resolves the entries of a literal SET schema or search_path value.
//
// Takes value (string) which is the setting after SQL quoting.
// Takes first (int) which locates the value when an attached catalogue is named.
// Takes single (bool) which restricts the schema setting to one entry.
//
// Returns *ast.SchemaChange which sets or resets the path.
// Returns error when the literal has malformed entries.
func (p *parser) literalSessionPath(value string, first int, single bool) (*ast.SchemaChange, error) {
	if value == "" {
		if single {
			return nil, p.syntaxErrorAt("DuckDB SET schema requires a nonempty entry")
		}
		return ast.NewSchemaChange(&ast.ResetSearchPath{}), nil
	}
	names, qualified, balanced := sessionPathNames(value)
	if !balanced {
		return nil, p.syntaxErrorAt("unterminated quote in the schema search path")
	}
	if single && len(names) > 1 {
		return nil, p.syntaxErrorAt("DuckDB SET schema takes one schema")
	}
	if !single && strings.HasSuffix(value, ",") && names[len(names)-1] == "" {
		names = names[:len(names)-1]
	}
	if slices.Contains(names, "") {
		return nil, p.syntaxErrorAt("empty entry in DuckDB schema search path")
	}
	if qualified {
		return p.unresolvedSessionPath(first), nil
	}
	return localSessionPath(names), nil
}

// sessionPathNames splits the value DuckDB parses after SQL quoting is removed.
//
// Quotes protect dots and commas. Doubled quotes name one quote and spaces are data.
//
// Takes value (string) which holds the decoded SQL setting.
//
// Returns names ([]string) which holds the entries in lookup order.
// Returns qualified (bool) which reports a catalogue qualifier.
// Returns balanced (bool) which reports whether every quoted name ended.
func sessionPathNames(value string) (names []string, qualified, balanced bool) {
	var name strings.Builder
	quoted := false
	for index := 0; index < len(value); index++ {
		switch char := value[index]; {
		case char == '"' && quoted && index+1 < len(value) && value[index+1] == '"':
			name.WriteByte(char)
			index++
		case char == '"':
			quoted = !quoted
		case !quoted && char == ',':
			names = append(names, name.String())
			name.Reset()
		default:
			qualified = qualified || !quoted && char == '.'
			name.WriteByte(char)
		}
	}
	return append(names, name.String()), qualified, !quoted
}

// localSessionPath appends the current catalogue's implicit main fallback after the
// explicitly ordered local entries.
//
// Takes names ([]string) which holds the explicit schema names.
//
// Returns *ast.SchemaChange which selects schemas in the current catalogue.
func localSessionPath(names []string) *ast.SchemaChange {
	if !slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, "main") }) {
		names = append(names, "main")
	}
	return ast.NewSchemaChange(&ast.SetSearchPath{Schemas: names, Local: false, RequireSchemas: true, FirstUnresolved: 0, FirstTypeSchemaExplicit: false})
}

// unresolvedSessionPath leaves catalogue-relative names unresolved when DuckDB needs an
// attached catalogue or must evaluate SQL to choose the session's schema.
//
// Takes first (int) which is the token index where the setting value starts.
//
// Returns *ast.SchemaChange which locates the warning and suspends unresolved mutations.
func (p *parser) unresolvedSessionPath(first int) *ast.SchemaChange {
	change := ast.NewSchemaChange(&ast.SetSearchPath{Schemas: nil, Local: false, RequireSchemas: true, FirstUnresolved: 0, FirstTypeSchemaExplicit: false})
	change.UnanalysedParts = []ast.Warning{{Span: p.absoluteSpan(first, p.Position),
		Message: "the migration schema search path cannot be identified from the supplied schema. Migration changes are skipped until RESET or DEFAULT restores the path", NullTestParameter: 0}}
	return change
}
