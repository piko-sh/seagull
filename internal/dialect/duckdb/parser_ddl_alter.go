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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// parseAlterTable parses an ALTER TABLE statement and dispatches to the matching variant
// parser.
//
// Takes engine (typeNormaliser) which resolves column type names for ALTER TABLE ADD
// COLUMN.
//
// Returns *ast.SchemaChange which describes the mutation, or nil when no recognised ALTER
// subcommand follows.
// Returns error when the target table name or subcommand cannot be parsed.
func (p *parser) parseAlterTable(engine typeNormaliser) (*ast.SchemaChange, error) {
	if err := p.expectKeywords("ALTER", keywordTABLE); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	schema, tableName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}

	mutation, err := p.parseAlterTableAction(engine, schema, tableName)
	if err != nil {
		return nil, err
	}
	if err := p.requireEnd(); err != nil {
		return nil, err
	}
	markIfExists(mutation, ifExists)
	return mutation, nil
}

// parseAlterTableAction parses the single action of an ALTER TABLE statement.
//
// Takes engine (typeNormaliser) which resolves column type names.
// Takes schema (string) which is the target table's schema.
// Takes tableName (string) which is the target table's name.
//
// Returns *ast.SchemaChange which describes the action.
// Returns error when the action is missing or malformed.
func (p *parser) parseAlterTableAction(engine typeNormaliser, schema, tableName string) (*ast.SchemaChange, error) {
	switch {
	case p.MatchKeyword("ADD"):
		return p.parseAlterTableAdd(engine, schema, tableName)
	case p.MatchKeyword(keywordDROP):
		return p.parseAlterTableDrop(schema, tableName)
	case p.MatchKeyword("ALTER"):
		return p.parseAlterTableAlterColumn(engine, schema, tableName)
	case p.MatchKeyword("RENAME"):
		return p.parseAlterTableRename(schema, tableName)
	case p.MatchKeyword(keywordSET):
		return p.parseAlterTableSet()
	default:
		return nil, p.syntaxErrorAt("expected ADD, DROP, ALTER, RENAME or SET")
	}
}

// parseAlterTableAdd parses a new DuckDB column, primary key or unique constraint.
//
// DuckDB rejects CHECK and FOREIGN KEY constraints added to an existing table.
//
// Takes engine (typeNormaliser) which resolves column type names.
// Takes schema (string) which is the target table's schema.
// Takes tableName (string) which is the target table's name.
//
// Returns *ast.SchemaChange which describes the addition.
// Returns error when the constraint or column cannot be parsed.
func (p *parser) parseAlterTableAdd(
	engine typeNormaliser, schema, tableName string,
) (*ast.SchemaChange, error) {
	if p.isDuckDBTableConstraint() {
		if err := p.rejectAddedCheckOrForeignKey(); err != nil {
			return nil, err
		}
		primaryKey, constraint, constraintError := p.parseDuckDBTableConstraint()
		if constraintError != nil {
			return nil, constraintError
		}
		var constraints []sqlmodel.Constraint
		if constraint != nil {
			constraints = append(constraints, *constraint)
		}
		mutation := ast.NewSchemaChange(&ast.AddConstraint{
			AlterTableTarget: ast.AlterTable(schema, tableName),
			Constraints:      constraints,
			PrimaryKey:       primaryKey,
			ConstraintName:   "",
			Check:            "",
			ReadingClauses:   nil,
			IndexScope:       ast.IndexNamesInSchema,
			IfNotExists:      false,
			FromDefinition:   false,
		})
		for _, column := range primaryKey {
			mutation.AdditionalMutations = append(mutation.AdditionalMutations, ast.NewSchemaChange(&ast.AlterColumn{
				AlterTableTarget: ast.AlterTable(schema, tableName),
				Column:           column,
				Action:           ast.SetNullability(false),
				Placement:        ast.Placement{},
				IfColumnExists:   false,
			}))
		}
		return mutation, nil
	}
	p.MatchKeyword(keywordCOLUMN)
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	start := p.Position
	column, _, columnError := p.parseDuckDBColumnDefinition(engine)
	if columnError != nil {
		return nil, columnError
	}
	if err := p.rejectAddedColumnConstraint(start); err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.AddColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Columns:          []sqlmodel.Column{column},
		IfNotExists:      ifNotExists,
		KeyNames:         nil,
		AttributeNames:   nil,
		ReadingClauses:   nil,
		Placement:        ast.Placement{},
	}), nil
}

// rejectAddedCheckOrForeignKey reports a syntax error for a CHECK or FOREIGN KEY ALTER
// TABLE ... ADD adds, as DuckDB has not implemented adding either to an existing table.
//
// Returns error which is the recorded syntax error, or nil for another constraint.
func (p *parser) rejectAddedCheckOrForeignKey() error {
	kind := p.Current()
	if kind.IsKeyword(tokenIdentifier, keywordCONSTRAINT) {
		kind = p.PeekAt(2)
	}
	if !kind.IsKeyword(tokenIdentifier, keywordCHECK) && !kind.IsKeyword(tokenIdentifier, "FOREIGN") {
		return nil
	}
	err := dialectkit.NewParseError(kind, "DuckDB cannot add a CHECK or FOREIGN KEY constraint to an existing table")
	p.recordSyntaxError(err)
	return err
}

// rejectAddedColumnConstraint reports a syntax error for a column ALTER TABLE ... ADD
// COLUMN declares with a constraint or as generated, which DuckDB refuses, because such a
// migration would pass code generation and then fail when it runs.
//
// Takes start (int) which is the index of the column definition's first token.
//
// Returns error which is the recorded syntax error, or nil when the column declares
// neither.
func (p *parser) rejectAddedColumnConstraint(start int) error {
	depth := 0
	for index := start; index < p.Position; index++ {
		current := p.Tokens[index]
		switch current.Kind {
		case tokenLeftParen:
			depth++
		case tokenRightParen:
			depth--
		default:
		}
		if depth != 0 || index == start {
			continue
		}
		switch current.Keyword(tokenIdentifier) {
		case keywordNOT, keywordPRIMARY, keywordUNIQUE, keywordCHECK, keywordREFERENCES, keywordGENERATED, keywordAS:
			err := dialectkit.NewParseError(current, "DuckDB cannot add a column with a constraint or a generated "+
				"column to an existing table: add the column, then use ALTER TABLE ... ALTER COLUMN ... SET NOT NULL")
			p.recordSyntaxError(err)
			return err
		}
	}
	return nil
}

// parseAlterTableDrop parses a DuckDB column drop and rejects DROP CONSTRAINT.
//
// Takes schema (string) which is the target table's schema.
// Takes tableName (string) which is the target table's name.
//
// Returns *ast.SchemaChange which describes the drop.
// Returns error when the statement drops a constraint or the identifier cannot be parsed.
func (p *parser) parseAlterTableDrop(schema, tableName string) (*ast.SchemaChange, error) {
	if p.IsKeyword(keywordCONSTRAINT) {
		return nil, p.syntaxErrorAt("DuckDB cannot drop a constraint from an existing table")
	}
	p.MatchKeyword(keywordCOLUMN)
	ifColumnExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	columnName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nil, nameError
	}
	cascade := p.MatchKeyword(keywordCASCADE)
	if !cascade {
		p.MatchKeyword(keywordRESTRICT)
	}
	mutation := ast.NewSchemaChange(&ast.DropColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Name:             columnName,
		Indexes:          ast.ColumnIndexesRestrict,
		IfColumnExists:   ifColumnExists,
		Cascade:          cascade,
		NestedPrefix:     "",
	})
	return mutation, nil
}

// parseAlterTableAlterColumn parses ALTER TABLE ... ALTER [COLUMN] name and its action,
// which is SET NOT NULL or DROP NOT NULL, which change whether the column may hold NULL,
// or [SET DATA] TYPE, SET DEFAULT or DROP DEFAULT.
//
// Takes engine (typeNormaliser) which resolves the type a TYPE action names.
// Takes schema (string) which is the target table's schema.
// Takes tableName (string) which is the target table's name.
//
// Returns *ast.SchemaChange which records the column being altered, with its nullability,
// default or type change.
// Returns error when the column name or the action is malformed.
func (p *parser) parseAlterTableAlterColumn(engine typeNormaliser, schema, tableName string) (*ast.SchemaChange, error) {
	p.MatchKeyword(keywordCOLUMN)
	columnName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		p.recordSyntaxError(nameError)
		return nil, nameError
	}
	change := &ast.AlterColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Column:           columnName,
		Action:           nil,
		Placement:        ast.Placement{},
		IfColumnExists:   false,
	}
	switch {
	case p.MatchKeyword(keywordSET):
		option, err := p.parseAlterColumnSet(engine, columnName)
		if err != nil {
			return nil, err
		}
		change.Action = option
	case p.MatchKeyword(keywordDROP):
		option, err := p.parseAlterColumnDrop()
		if err != nil {
			return nil, err
		}
		change.Action = option
	case p.MatchKeyword(keywordTYPE):
		sqlType, arrayDimensions := p.parseColumnType(engine)
		p.skipAlterColumnUsing()
		change.Action = ast.ColumnType(columnName, sqlType, arrayDimensions)
	default:
		return nil, p.syntaxErrorAt("expected SET, DROP or TYPE after the column name")
	}
	return ast.NewSchemaChange(change), nil
}

// parseAlterColumnSet parses what follows SET in an ALTER COLUMN action, one of NOT NULL,
// DEFAULT expression or DATA TYPE type.
//
// Takes engine (typeNormaliser) which resolves the type a DATA TYPE action names.
// Takes columnName (string) which names the affected column.
//
// Returns ast.ColumnChange which records the nullability, default or type change.
// Returns error when the action is malformed.
func (p *parser) parseAlterColumnSet(engine typeNormaliser, columnName string) (ast.ColumnChange, error) {
	switch {
	case p.MatchKeyword(keywordNOT):
		if err := p.expectKeywords(keywordNULL); err != nil {
			p.recordSyntaxError(err)
			return nil, err
		}
		return ast.SetNullability(false), nil
	case p.MatchKeyword(keywordDEFAULT):
		return ast.SetDefault(true), p.skipDuckDBDefaultValue()
	case p.MatchKeyword("DATA"):
		if err := p.expectKeywords(keywordTYPE); err != nil {
			p.recordSyntaxError(err)
			return nil, err
		}
		sqlType, arrayDimensions := p.parseColumnType(engine)
		p.skipAlterColumnUsing()
		return ast.ColumnType(columnName, sqlType, arrayDimensions), nil
	default:
		return nil, p.syntaxErrorAt("expected NOT NULL, DEFAULT or DATA TYPE after SET")
	}
}

// parseAlterColumnDrop parses the NOT NULL or DEFAULT that follows DROP in an ALTER
// COLUMN action.
//
// Returns ast.ColumnChange which records the nullability or default change.
// Returns error when the action is malformed.
func (p *parser) parseAlterColumnDrop() (ast.ColumnChange, error) {
	if p.MatchKeyword(keywordNOT) {
		if err := p.expectKeywords(keywordNULL); err != nil {
			p.recordSyntaxError(err)
			return nil, err
		}
		return ast.SetNullability(true), nil
	}
	if err := p.expectKeywords(keywordDEFAULT); err != nil {
		p.recordSyntaxError(err)
		return nil, err
	}
	return ast.SetDefault(false), nil
}

// skipAlterColumnUsing consumes the USING expression that converts a column's values to
// its new type.
func (p *parser) skipAlterColumnUsing() {
	if !p.MatchKeyword(keywordUSING) {
		return
	}
	for !p.AtEnd() {
		p.Advance()
	}
}

// parseAlterTableRename parses ALTER TABLE ... RENAME for both the table itself and
// individual columns.
//
// Takes schema (string) which is the target table's schema.
// Takes tableName (string) which is the target table's name.
//
// Returns *ast.SchemaChange which describes the rename.
// Returns error when any identifier cannot be parsed.
func (p *parser) parseAlterTableRename(schema, tableName string) (*ast.SchemaChange, error) {
	if p.MatchKeyword("TO") {
		newName, nameError := p.parseIdentifierOrKeyword()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewSchemaChange(&ast.RenameRelation{
			AlteredRelation: ast.AlteredRelation{
				AlterTableTarget: ast.AlterTable(schema, tableName),
				TargetKind:       ast.ObjectKindAny,
			},
			NewName: newName,

			IndexScope: ast.IndexNamesInSchema,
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
		AlterTableTarget: ast.AlterTable(schema, tableName),
		From:             oldName,
		To:               newName,
		IfColumnExists:   false,
	}), nil
}

// parseAlterTableSet parses DuckDB's table settings and rejects SET SCHEMA.
//
// Returns *ast.SchemaChange which is always nil.
// Returns error when the statement says SET SCHEMA.
func (p *parser) parseAlterTableSet() (*ast.SchemaChange, error) {
	if p.IsKeyword(keywordSCHEMA) {
		return nil, p.syntaxErrorAt("DuckDB cannot move a table or view to another schema")
	}
	return nil, nil
}
