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

package mysql

import (
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// parseAlterTable parses an ALTER TABLE statement and every action in its action list.
// The first schema-affecting action's mutation carries the others, in order, as its
// additional mutations, so ALTER TABLE t ADD COLUMN a int, DROP COLUMN b applies both.
//
// Takes engine (*Dialect) which supplies type normalisation for any column definitions in
// the action list.
//
// Returns *ast.SchemaChange which describes the mutations, or nil when no
// schema-affecting action is found.
// Returns error when the statement is malformed.
func (p *parser) parseAlterTable(engine *Dialect) (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence("ALTER", keywordTABLE); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	schema, tableName, nameError := p.parseSchemaQualifiedName()
	if nameError != nil {
		return nil, nameError
	}

	var actions []*ast.SchemaChange
	for !p.AtEnd() && p.Current().Kind != tokenSemicolon {
		result, actionError := p.parseAlterTableAction(engine, schema, tableName)
		if actionError != nil {
			return nil, actionError
		}
		if result != nil {
			actions = append(actions, result)
			actions = append(actions, result.AdditionalMutations...)
			result.AdditionalMutations = nil
		}

		if p.Current().Kind != tokenComma {
			break
		}
		p.Advance()
	}

	for _, action := range actions {
		action.SetAlterTableTarget(ifExists, false)
	}
	return collectAlterTableActions(actions), nil
}

// parseAlterTableAction dispatches one ALTER TABLE action keyword.
//
// An action the catalogue does not record, such as ALGORITHM = INPLACE or ADD PARTITION,
// is passed over up to the next comma. Any other action must be read whole.
//
// Takes engine (*Dialect) which supplies type normalisation for nested column
// definitions.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the action, or nil when the action does not
// affect the schema.
// Returns error when the action clause is malformed.
func (p *parser) parseAlterTableAction(
	engine *Dialect, schema, tableName string,
) (*ast.SchemaChange, error) {
	if p.IsKeyword("ADD", keywordDROP) && p.unrecordedAlterTableTarget() {
		return nil, p.skipAlterTableMiscAction()
	}
	if p.MatchKeyword("ADD") {
		return p.parseAlterTableAdd(engine, schema, tableName)
	}
	if p.MatchKeyword(keywordDROP) {
		return p.parseAlterTableDrop(engine, schema, tableName)
	}
	if p.MatchKeyword("MODIFY") {
		return p.parseAlterTableModify(engine, schema, tableName)
	}
	if p.MatchKeyword("CHANGE") {
		return p.parseAlterTableChange(engine, schema, tableName)
	}
	if p.MatchKeyword("RENAME") {
		return p.parseAlterTableRename(schema, tableName)
	}
	if p.MatchKeyword("ALTER") {
		return p.parseAlterTableAlterColumn(schema, tableName)
	}

	return p.parseAlterTableOptions(schema, tableName)
}

// parseAlterTableAdd parses an ADD COLUMN or ADD CONSTRAINT action, including the
// parenthesised column list of ADD [COLUMN] (column, ...).
//
// Takes engine (*Dialect) which supplies type normalisation for the new column
// definition.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the addition.
// Returns error when the action clause is malformed.
func (p *parser) parseAlterTableAdd(
	engine *Dialect, schema, tableName string,
) (*ast.SchemaChange, error) {
	if p.isMySQLTableConstraint() {
		return p.parseAlterAddConstraint(schema, tableName)
	}

	p.MatchKeyword(keywordCOLUMN)

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	if p.Current().Kind == tokenLeftParen {
		return p.parseAlterTableAddColumns(engine, schema, tableName, ifNotExists)
	}

	column, _, columnError := p.parseMySQLColumnDefinition(engine, false)
	if columnError != nil {
		return nil, columnError
	}

	placement, placementError := p.parsePlacement()
	if placementError != nil {
		return nil, placementError
	}

	mutation := ast.NewSchemaChange(&ast.AddColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Columns:          []sqlmodel.Column{column},
		IfNotExists:      ifNotExists,
		Placement: ast.Placement{
			Kind:   placement.Kind,
			Anchor: placement.Anchor,
		},
		KeyNames:       nil,
		AttributeNames: nil,
		ReadingClauses: nil,
	})
	p.attachColumnConstraints(mutation, schema, tableName)
	return mutation, nil
}

// parseAlterAddConstraint records the constraint and the nullability of its key columns.
//
// Takes schema (string) which qualifies the table name.
// Takes tableName (string) which names the table receiving the constraint.
//
// Returns *ast.SchemaChange which adds the constraint.
// Returns error when the constraint cannot be parsed.
func (p *parser) parseAlterAddConstraint(schema, tableName string) (*ast.SchemaChange, error) {
	primaryKey, constraint, constraintError := p.parseMySQLTableConstraint()
	if constraintError != nil {
		return nil, constraintError
	}
	var constraints []sqlmodel.Constraint
	if constraint != nil {
		constraints = append(constraints, *constraint)
	}
	addition := &ast.AddConstraint{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Constraints:      constraints,
		PrimaryKey:       primaryKey,
		ConstraintName:   "",
		Check:            "",
		ReadingClauses:   nil,
		IndexScope:       ast.IndexNamesInSchema,
		IfNotExists:      false,
		FromDefinition:   false,
	}
	mutation := ast.NewSchemaChange(addition)
	for _, column := range primaryKey {
		mutation.AdditionalMutations = append(mutation.AdditionalMutations, ast.NewSchemaChange(&ast.AlterColumn{
			AlterTableTarget: ast.AlterTable(schema, tableName),
			Column:           column,
			Action:           ast.SetNullability(false),
			Placement:        ast.Placement{},
			IfColumnExists:   false,
		}))
	}
	p.attachDeclaredIndexes(mutation, addition.Table)
	return mutation, nil
}

// parseAlterTableAddColumns parses the parenthesised column list of ADD [COLUMN] (column,
// ...), which adds each column in turn at the end of the table.
//
// Takes engine (*Dialect) which supplies type normalisation for the new columns.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
// Takes ifNotExists (bool) which is true when the action says IF NOT EXISTS.
//
// Returns *ast.SchemaChange which adds the first column and carries the others, in order,
// as its additional mutations.
// Returns error when a column definition is malformed or the list is not closed.
func (p *parser) parseAlterTableAddColumns(
	engine *Dialect, schema, tableName string, ifNotExists bool,
) (*ast.SchemaChange, error) {
	p.Advance()
	var added []*ast.SchemaChange
	for {
		column, _, columnError := p.parseMySQLColumnDefinition(engine, false)
		if columnError != nil {
			return nil, columnError
		}
		added = append(added, ast.NewSchemaChange(&ast.AddColumn{
			AlterTableTarget: ast.AlterTable(schema, tableName),
			Columns:          []sqlmodel.Column{column},
			IfNotExists:      ifNotExists,
			Placement: ast.Placement{
				Kind:   ast.PlacementDefault,
				Anchor: "",
			},
			KeyNames:       nil,
			AttributeNames: nil,
			ReadingClauses: nil,
		}))
		if p.Current().Kind != tokenComma {
			break
		}
		p.Advance()
	}
	if p.Current().Kind != tokenRightParen {
		return nil, p.syntaxErrorAt("expected ',' or ')' after a column definition")
	}
	p.Advance()
	p.attachColumnConstraints(added[len(added)-1], schema, tableName)
	return collectAlterTableActions(added), nil
}

// parseAlterTableDrop parses an ALTER TABLE drop action and rejects DROP CHECK on
// MariaDB.
//
// Takes engine (*Dialect) which supplies the index dependency rule and the engine's way
// of naming constraints, which tells MariaDB apart.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the drop, or nil when the dropped item does
// not affect the catalogue.
// Returns error when the action clause is malformed.
func (p *parser) parseAlterTableDrop(engine *Dialect, schema, tableName string) (*ast.SchemaChange, error) {
	if p.MatchKeyword(keywordPRIMARY) {
		p.MatchKeyword(keywordKEY)
		return droppedPrimaryKey(schema, tableName), nil
	}
	if p.MatchKeyword(keywordINDEX) || p.MatchKeyword(keywordKEY) {
		return p.parseDroppedIndex(schema, tableName)
	}
	if p.MatchKeyword(keywordFOREIGN) {
		if _, err := p.ExpectKeyword(keywordKEY); err != nil {
			return nil, err
		}
		return p.parseDroppedConstraint(schema, tableName)
	}
	if p.IsKeyword(keywordCHECK) && engine.settings.NoDropCheck {
		return nil, dialectkit.NewParseError(p.Current(), "MariaDB drops a check with DROP CONSTRAINT and has no DROP CHECK")
	}
	if p.MatchKeyword(keywordCONSTRAINT) || p.MatchKeyword(keywordCHECK) {
		return p.parseDroppedConstraint(schema, tableName)
	}
	return p.parseDroppedColumn(engine, schema, tableName)
}

// parseDroppedIndex parses the rest of a DROP INDEX or DROP KEY action. Dropping the
// index named PRIMARY drops the primary key.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the drop.
// Returns error when the index name is malformed.
func (p *parser) parseDroppedIndex(schema, tableName string) (*ast.SchemaChange, error) {
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	indexName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(indexName, primaryKeyName) {
		return droppedPrimaryKey(schema, tableName), nil
	}
	return ast.NewSchemaChange(&ast.DropIndex{
		Index:     sqlmodel.TableName{Schema: schema, Name: indexName},
		Table:     sqlmodel.TableName{Schema: schema, Name: tableName},
		DropGuard: ast.DropGuard{IfExists: ifExists},
	}), nil
}

// parseDroppedColumn parses a DROP [COLUMN] [IF EXISTS] name action.
//
// Takes engine (*Dialect) which supplies the index dependency rule.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the drop.
// Returns error when the column name is malformed.
func (p *parser) parseDroppedColumn(engine *Dialect, schema, tableName string) (*ast.SchemaChange, error) {
	p.MatchKeyword(keywordCOLUMN)
	ifColumnExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	columnName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}

	mutation := ast.NewSchemaChange(&ast.DropColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Name:             columnName,
		Indexes:          engine.settings.DroppedColumnIndexes,
		IfColumnExists:   ifColumnExists,
		NestedPrefix:     "",
		Cascade:          false,
	})
	return mutation, nil
}

// parseAlterTableModify parses a MODIFY COLUMN action.
//
// Takes engine (*Dialect) which supplies type normalisation for the modified column.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the column change.
// Returns error when the column definition is malformed.
func (p *parser) parseAlterTableModify(
	engine *Dialect, schema, tableName string,
) (*ast.SchemaChange, error) {
	p.MatchKeyword(keywordCOLUMN)
	ifColumnExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	column, _, columnError := p.parseMySQLColumnDefinition(engine, true)
	if columnError != nil {
		return nil, columnError
	}

	placement, placementError := p.parsePlacement()
	if placementError != nil {
		return nil, placementError
	}

	altered := &ast.AlterColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Column:           column.Name,
		Action: &ast.ReplaceColumn{
			Definition:     column,
			RefusesNullKey: p.takeExplicitNull(),
		},
		Placement: ast.Placement{
			Kind:   placement.Kind,
			Anchor: placement.Anchor,
		},
		IfColumnExists: false,
	}
	mutation := ast.NewSchemaChange(altered)
	altered.IfColumnExists = ifColumnExists
	p.attachColumnConstraints(mutation, schema, tableName)
	return mutation, nil
}

// parseAlterTableChange parses a CHANGE COLUMN action.
//
// Takes engine (*Dialect) which supplies type normalisation for the new column
// definition.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes an in-place change when the name stays, or a
// rename that carries the change of the renamed column as an additional mutation.
// Returns error when the column definition is malformed.
func (p *parser) parseAlterTableChange(
	engine *Dialect, schema, tableName string,
) (*ast.SchemaChange, error) {
	p.MatchKeyword(keywordCOLUMN)
	ifColumnExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	oldName, oldError := p.parseIdentifierOrKeyword()
	if oldError != nil {
		return nil, oldError
	}

	column, _, columnError := p.parseMySQLColumnDefinition(engine, true)
	if columnError != nil {
		return nil, columnError
	}

	placement, placementError := p.parsePlacement()
	if placementError != nil {
		return nil, placementError
	}

	altered := &ast.AlterColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Column:           column.Name,
		Action: &ast.ReplaceColumn{
			Definition:     column,
			RefusesNullKey: p.takeExplicitNull(),
		},
		Placement: ast.Placement{
			Kind:   placement.Kind,
			Anchor: placement.Anchor,
		},
		IfColumnExists: false,
	}
	change := ast.NewSchemaChange(altered)
	altered.IfColumnExists = ifColumnExists
	p.attachColumnConstraints(change, schema, tableName)
	if strings.EqualFold(oldName, column.Name) {
		return change, nil
	}

	rename := ast.NewSchemaChange(&ast.RenameColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		From:             oldName,
		To:               column.Name,
		IfColumnExists:   ifColumnExists,
	})
	rename.AdditionalMutations = []*ast.SchemaChange{change}
	return rename, nil
}

// parseAlterTableRename parses a RENAME TABLE or RENAME COLUMN action.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the current target table name.
//
// Returns *ast.SchemaChange which describes the rename.
// Returns error when the rename clause is malformed.
func (p *parser) parseAlterTableRename(schema, tableName string) (*ast.SchemaChange, error) {
	if p.MatchKeyword(keywordCOLUMN) {
		oldName, oldError := p.parseIdentifierOrKeyword()
		if oldError != nil {
			return nil, oldError
		}
		if _, err := p.ExpectKeyword(keywordTO); err != nil {
			return nil, err
		}
		newName, newError := p.parseIdentifierOrKeyword()
		if newError != nil {
			return nil, newError
		}
		return ast.NewSchemaChange(&ast.RenameColumn{
			AlterTableTarget: ast.AlterTable(schema, tableName),
			From:             oldName,
			To:               newName,
			IfColumnExists:   false,
		}), nil
	}

	if p.MatchKeyword(keywordINDEX) || p.MatchKeyword(keywordKEY) {
		return nil, p.skipRenamedName()
	}

	if !p.MatchKeyword(keywordTO) {
		p.MatchKeyword(keywordAS)
	}
	newSchema, newName, nameError := p.parseSchemaQualifiedName()
	if nameError != nil {
		return nil, nameError
	}
	return tableRename(schema, tableName, newSchema, newName), nil
}

// skipRenamedName consumes the old name, TO and the new name of a RENAME of something the
// catalogue does not record, such as an index.
//
// Returns error when a name or TO is missing.
func (p *parser) skipRenamedName() error {
	if _, err := p.parseIdentifierOrKeyword(); err != nil {
		return err
	}
	if _, err := p.ExpectKeyword(keywordTO); err != nil {
		return err
	}
	_, err := p.parseIdentifierOrKeyword()
	return err
}
