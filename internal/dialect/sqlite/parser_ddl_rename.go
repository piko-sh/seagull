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

package sqlite

import "seagull.sh/seagull/internal/dialect/ast"

// parseAlterTableRename parses an ALTER TABLE RENAME action covering both table rename
// and column rename.
//
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the rename.
// Returns error when the action is malformed.
func (p *parser) parseAlterTableRename(tableName string) (*ast.SchemaChange, error) {
	if p.MatchKeyword("TO") {
		newName, nameError := p.parseIdentifierOrKeyword()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewSchemaChange(&ast.RenameRelation{
			AlteredRelation: ast.AlteredRelation{
				AlterTableTarget: ast.AlterTable("", tableName),
				TargetKind:       ast.ObjectKindTable,
			},
			NewName:    newName,
			IndexScope: ast.IndexNamesBesideRelations,
		}), nil
	}

	p.MatchKeyword(keywordCOLUMN)
	oldName, oldError := p.parseIdentifierOrKeyword()
	if oldError != nil {
		return nil, oldError
	}
	if _, err := p.ExpectKeyword("TO"); err != nil {
		return nil, err
	}
	newName, newError := p.parseIdentifierOrKeyword()
	if newError != nil {
		return nil, newError
	}
	return ast.NewSchemaChange(&ast.RenameColumn{
		AlterTableTarget: ast.AlterTable("", tableName),
		From:             oldName,
		To:               newName,
		IfColumnExists:   false,
	}), nil
}
