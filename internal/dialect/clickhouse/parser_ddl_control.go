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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// parseExplain handles `EXPLAIN [AST | PLAN | PIPELINE | ESTIMATE | SYNTAX] [settings
// ...] <statement>`.
//
// The body is consumed opaquely because EXPLAIN is read-only and the catalogue does not
// record it.
//
// Returns *ast.SchemaChange which is always nil because EXPLAIN is read-only.
// Returns error which is always nil.
func (p *parser) parseExplain() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("EXPLAIN"); err != nil {
		return nil, err
	}
	p.consumeRemainder()
	return nil, nil
}

// parseDescribeTable handles `DESCRIBE [TABLE] [db.]name` / `DESC [TABLE] [db.]name`.
//
// Read-only introspection with no catalogue effect.
//
// Returns *ast.SchemaChange which is always nil because DESCRIBE is read-only.
// Returns error when the DESCRIBE or DESC keyword is absent.
func (p *parser) parseDescribeTable() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("DESCRIBE", "DESC"); err != nil {
		return nil, err
	}
	p.consumeRemainder()
	return nil, nil
}

// parseCheckTable handles `CHECK TABLE [db.]name [PARTITION expr | PART 'name']`.
//
// Read-only data-integrity verification.
//
// Returns *ast.SchemaChange which is always nil because CHECK is read-only.
// Returns error which is always nil.
func (p *parser) parseCheckTable() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence("CHECK", "TABLE"); err != nil {
		return nil, err
	}
	p.consumeRemainder()
	return nil, nil
}

// parseBackup handles `BACKUP {TABLE | DATABASE | DICTIONARY} name [, ...] TO destination
// [SETTINGS ...]`.
//
// Returns *ast.SchemaChange which carries the statement body under EngineSpecific.
// Returns error which is always nil.
func (p *parser) parseBackup() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("BACKUP"); err != nil {
		return nil, err
	}
	body := p.consumeRemainderAsText()
	return ast.NewSchemaChange(&ast.Backup{Body: body}), nil
}

// parseRestore handles `RESTORE {TABLE | DATABASE | DICTIONARY} name [, ...] FROM source
// [SETTINGS ...]`.
//
// Returns *ast.SchemaChange which carries the statement body under EngineSpecific.
// Returns error which is always nil.
func (p *parser) parseRestore() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("RESTORE"); err != nil {
		return nil, err
	}
	body := p.consumeRemainderAsText()
	return ast.NewSchemaChange(&ast.Restore{Body: body}), nil
}

// parseKillQuery handles `KILL QUERY [ON CLUSTER c] WHERE predicate [SYNC | ASYNC |
// TEST]`.
//
// Returns *ast.SchemaChange which carries the statement body under EngineSpecific.
// Returns error which is always nil.
func (p *parser) parseKillQuery() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence("KILL", "QUERY"); err != nil {
		return nil, err
	}
	body := p.consumeRemainderAsText()
	return ast.NewSchemaChange(&ast.KillQuery{Body: body}), nil
}

// parseKillMutation handles `KILL MUTATION [ON CLUSTER c] WHERE predicate [SYNC | ASYNC |
// TEST]`.
//
// Returns *ast.SchemaChange which carries the statement body under EngineSpecific.
// Returns error which is always nil.
func (p *parser) parseKillMutation() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence("KILL", "MUTATION"); err != nil {
		return nil, err
	}
	body := p.consumeRemainderAsText()
	return ast.NewSchemaChange(&ast.KillMutation{Body: body}), nil
}

// parseAttachTable handles `ATTACH {TABLE | VIEW | DICTIONARY | DATABASE} [IF NOT EXISTS]
// [db.]name [ON CLUSTER c] [...]`.
//
// The object kind keyword is required because classifyAttachStatement only routes here
// when one of the recognised object keywords is present. ClickHouse rejects a bare
// `ATTACH name`.
//
// Returns *ast.SchemaChange which describes the attach and carries the statement body
// under EngineSpecific.
// Returns error when the object kind keyword or the qualified name fails to parse.
func (p *parser) parseAttachTable() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordAttach); err != nil {
		return nil, err
	}
	object, err := p.ExpectKeyword(objectKindTable, objectKindView, objectKindDictionary, objectKindDatabase)
	if err != nil {
		return nil, err
	}
	if _, err := p.MatchIfNotExists(); err != nil {
		return nil, err
	}
	database, name, err := p.parseDatabaseQualifiedName()
	if err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.AttachTable{
		Target: sqlmodel.TableName{Schema: database, Name: name},
		Object: object.Value,
		Body:   p.consumeRemainderAsText(),
	}), nil
}

// parseDetachTable handles `DETACH {TABLE | VIEW | DICTIONARY | DATABASE} [IF EXISTS]
// [db.]name [ON CLUSTER c] [PERMANENTLY] [SYNC]`.
//
// The object kind keyword is required because classifyDetachStatement only routes here
// when one of the recognised object keywords is present. ClickHouse rejects a bare
// `DETACH name`.
//
// Returns *ast.SchemaChange which describes the detach and carries the statement body
// under EngineSpecific.
// Returns error when the object kind keyword or the qualified name fails to parse.
func (p *parser) parseDetachTable() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordDetach); err != nil {
		return nil, err
	}
	object, err := p.ExpectKeyword(objectKindTable, objectKindView, objectKindDictionary, objectKindDatabase)
	if err != nil {
		return nil, err
	}
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	database, name, err := p.parseDatabaseQualifiedName()
	if err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.DetachTable{
		Target:   sqlmodel.TableName{Schema: database, Name: name},
		Object:   object.Value,
		IfExists: ifExists,
		Body:     p.consumeRemainderAsText(),
	}), nil
}
