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
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// parseAlterPartitionOperation handles the partition family of ALTER TABLE actions.
//
// The recognised forms are FREEZE / UNFREEZE PARTITION expr [WITH NAME 'name'], ATTACH
// PARTITION expr [FROM source] and ATTACH PARTITION ALL FROM source, DETACH PARTITION /
// PART expr, DROP PARTITION / PART expr, MOVE PARTITION expr TO {TABLE name | DISK 'name'
// | VOLUME 'name'}, REPLACE PARTITION expr FROM source, and FETCH PARTITION expr FROM
// 'path'. Each action carries its target, partition expression and optional source,
// destination or backup name.
//
// Takes database (string) which is the target database name.
// Takes table (string) which is the target table name.
// Takes operation (string) which is the partition operation keyword.
// Takes presetIsPart (bool) which, when true, signals that the caller has already
// consumed the PART or PARTITION keyword upstream (the `DROP DETACHED PART` / `DROP
// DETACHED PARTITION` form goes through parseAlterDropDetached, which consumes the
// keyword before dispatching) so the helper does not re-consume it. When false the helper
// expects PART or PARTITION at the cursor and consumes whichever appears, defaulting to
// PARTITION when neither is present.
//
// Returns *ast.SchemaChange which describes the captured partition op.
// Returns error when a malformed tail clause is encountered.
func (p *parser) parseAlterPartitionOperation(database, table, operation string, presetIsPart bool) (*ast.SchemaChange, error) {
	partition, err := p.readPartitionAction(database, table, operation, presetIsPart)
	if err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(partition), nil
}

// readPartitionAction reads the partition operands before the statement modifiers.
//
// Takes database (string) which qualifies the target table.
// Takes table (string) which names the affected table.
// Takes operation (string) which names the partition operation.
// Takes presetIsPart (bool) which records that the PART keyword was already consumed.
//
// Returns *ast.PartitionAction which holds the selected partition or part.
// Returns error when an operand is missing or malformed.
func (p *parser) readPartitionAction(database, table, operation string, presetIsPart bool) (*ast.PartitionAction, error) {
	isPart := presetIsPart
	if !presetIsPart {
		switch {
		case p.MatchKeyword(keywordPart):
			isPart = true
		case p.MatchKeyword(keywordPartition):
			isPart = false
		default:
			isPart = false
		}
	}
	target := keywordPartition
	if isPart {
		target = keywordPart
	}
	partition := &ast.PartitionAction{
		Table:         sqlmodel.TableName{Schema: database, Name: table},
		Action:        operation,
		Target:        target,
		ClusterClause: ast.ClusterClause{},
		Expression:    "",
		Destination:   "",
		Source:        sqlmodel.TableName{},
		Backup:        "",
		Detached:      false,
	}
	if operation == keywordAttach && p.MatchKeyword(kwAll) {
		partition.Expression = kwAll
		if p.MatchKeyword(keywordFrom) {
			schema, source, sourceErr := p.parseDatabaseQualifiedName()
			if sourceErr != nil {
				return nil, sourceErr
			}
			partition.Source = sqlmodel.TableName{Schema: schema, Name: source}
		}
		return partition, nil
	}
	partition.Expression = p.captureAlterPartitionExpression()
	if err := p.captureAlterPartitionTail(partition); err != nil {
		return nil, err
	}
	return partition, nil
}

// captureAlterPartitionExpression reads the partition expression following PARTITION /
// PART. Stops at one of the recognised tail keywords (FROM, TO, WITH, USING).
//
// Returns string which is the trimmed partition expression text.
func (p *parser) captureAlterPartitionExpression() string {
	var builder strings.Builder
	depth := 0
	for !p.AtEnd() {
		current := p.Current()
		if depth == 0 && current.Kind == tokenIdentifier && isPartitionTailKeyword(current) {
			break
		}
		if depth == 0 && current.Kind == tokenComma {
			break
		}
		switch current.Kind {
		case tokenLeftParen:
			depth++
		case tokenRightParen:
			if depth == 0 {
				return strings.TrimSpace(builder.String())
			}
			depth--
		default:
		}
		writeTokenAsSourceText(&builder, current)
		builder.WriteByte(' ')
		p.Advance()
	}
	return strings.TrimSpace(builder.String())
}

// captureAlterPartitionTail reads a partition action's destination and optional backup
// name.
//
// Takes partition (*ast.PartitionAction) which receives the parsed partition operands.
//
// Returns error when the WITH tail is malformed.
func (p *parser) captureAlterPartitionTail(partition *ast.PartitionAction) error {
	for !p.AtEnd() {
		switch {
		case p.MatchKeyword(keywordFrom):
			partition.Destination = p.captureAlterPartitionExpression()
		case p.MatchKeyword(keywordTo):
			p.captureAlterPartitionMoveDestination(partition)
		case p.MatchKeyword(keywordWith):
			if !p.MatchKeyword(keywordName) {
				return dialectkit.NewParseError(p.Current(), "expected NAME after WITH")
			}
			if p.Current().Kind != tokenString {
				return dialectkit.NewParseError(p.Current(), "expected string literal after WITH NAME")
			}
			partition.Backup = p.Current().Value
			p.Advance()
		default:
			return nil
		}
	}
	return nil
}

// captureAlterPartitionMoveDestination reads the destination spec after a `TO` keyword.
//
// Takes partition (*ast.PartitionAction) which receives the parsed partition operands.
func (p *parser) captureAlterPartitionMoveDestination(partition *ast.PartitionAction) {
	if p.IsKeyword("TABLE", "DISK", "VOLUME") {
		destinationKind := p.Current().Keyword(tokenIdentifier)
		p.Advance()
		value := p.captureAlterPartitionExpression()
		partition.Destination = destinationKind + " " + value
		return
	}
	partition.Destination = p.captureAlterPartitionExpression()
}

// isPartitionTailKeyword reports whether the identifier marks the end of a partition
// expression and the start of a destination or backup-name clause.
//
// Takes candidate (token) which is the token to test, and a delimited identifier never
// matches.
//
// Returns bool which is true when the identifier is a partition tail keyword.
func isPartitionTailKeyword(candidate token) bool {
	switch candidate.Keyword(tokenIdentifier) {
	case keywordFrom, keywordTo, keywordWith, "USING":
		return true
	default:
		return false
	}
}
