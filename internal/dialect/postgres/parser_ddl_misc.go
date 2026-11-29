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
	"fmt"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

// sequenceRelationColumns holds the columns a query reading a sequence as a relation
// sees, as SELECT * FROM a sequence returns them. They are its last value, the count of
// values logged ahead and whether nextval has been called, none of them ever NULL.
var sequenceRelationColumns = []sqlmodel.Column{
	sqlmodel.NewColumn("last_value", sqlmodel.NewIntegerType("int8", widthBigint, false), false),
	sqlmodel.NewColumn("log_cnt", sqlmodel.NewIntegerType("int8", widthBigint, false), false),
	sqlmodel.NewColumn("is_called", sqlmodel.NewSQLType(sqlmodel.TypeCategoryBoolean, "bool"), false),
}

// parseDropTable parses a DROP TABLE statement.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the schema-qualified name fails to parse.
func (p *parser) parseDropTable() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordDROP, keywordTABLE); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	return p.parseDropTargets(func() (*ast.SchemaChange, error) {
		schema, tableName, nameError := p.parseRelationName()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewDropTable(sqlmodel.TableName{Schema: schema, Name: tableName}, ifExists), nil
	}, true)
}

// parseDropTargets reads the comma-separated objects a DROP statement names, then its
// CASCADE or RESTRICT.
//
// Takes target (func() (*ast.SchemaChange, error)) which reads one object and returns the
// mutation that drops it.
// Takes recordCascade (bool) which marks every mutation when the statement says CASCADE.
//
// Returns *ast.SchemaChange which drops the first object and carries the drops of the
// others.
// Returns error when an object fails to parse.
func (p *parser) parseDropTargets(target func() (*ast.SchemaChange, error), recordCascade bool) (*ast.SchemaChange, error) {
	var drops []*ast.SchemaChange
	for {
		drop, err := target()
		if err != nil {
			return nil, err
		}
		drops = append(drops, drop)
		if p.Current().Kind != tokenComma {
			break
		}
		p.Advance()
	}
	if p.MatchKeyword(keywordCASCADE) && recordCascade {
		for _, drop := range drops {
			switch op := drop.Op.(type) {
			case *ast.DropType:
				op.Cascade = true
			case *ast.DropExtension:
				op.Cascade = true
			case *ast.DropTable:
				op.Cascade = true
			case *ast.DropView:
				op.Cascade = true
			}
		}
	}
	p.MatchKeyword(keywordRESTRICT)
	drops[0].AdditionalMutations = drops[1:]
	return drops[0], nil
}

// parseAlterTable parses an ALTER TABLE statement and dispatches to the matching action
// handler.
//
// Takes engine (*Dialect) which supplies type-resolution context.
//
// Returns *ast.SchemaChange which describes the mutation, or nil when no recognised
// action follows.
// Returns error when a sub-clause fails to parse.
func (p *parser) parseAlterTable(engine *Dialect) (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence("ALTER", keywordTABLE); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	only := p.MatchKeyword("ONLY")

	schema, tableName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}

	var first, tail *ast.SchemaChange
	for {
		if !p.AtEnd() && !p.IsKeyword(alterTableActions...) {
			return first, nil
		}
		rename := p.IsKeyword("RENAME")
		next, parseError := p.parseAlterTableAction(engine, schema, tableName)
		if parseError != nil {
			return nil, parseError
		}
		if !rename {
			p.skipToActionEnd()
		}
		first, tail = mergeAlterTableActions(first, tail, next, ifExists, only)
		if p.Current().Kind != tokenComma {
			return first, nil
		}
		p.Advance()
		if p.Current().Kind == tokenComma {
			return nil, p.syntaxError(fmt.Sprintf("ALTER TABLE %q: consecutive commas in action list", tableName))
		}
	}
}

// mergeAlterTableActions appends the mutations of one ALTER TABLE action to those of the
// actions before it. Consecutive ADD COLUMN actions with the same IF NOT EXISTS merge
// into one mutation, and every other action is chained after the first.
//
// Takes first (*ast.SchemaChange) which is the statement's first mutation, or nil.
// Takes tail (*ast.SchemaChange) which is the mutation recorded last, or nil.
// Takes next (*ast.SchemaChange) which holds the action's mutations.
// Takes ifExists (bool) which is true when the statement says IF EXISTS.
// Takes only (bool) which is true when the statement says ONLY.
//
// Returns merged (*ast.SchemaChange) which is the statement's first mutation.
// Returns last (*ast.SchemaChange) which is the mutation recorded last.
func mergeAlterTableActions(
	first, tail, next *ast.SchemaChange,
	ifExists, only bool,
) (merged, last *ast.SchemaChange) {
	merged, last = first, tail
	for _, action := range flattenMutations(next) {
		action.SetAlterTableTarget(ifExists, only)
		switch {
		case merged == nil:
			merged, last = action, action
		case mergeAddedColumns(last, action):
		default:
			merged.AdditionalMutations = append(merged.AdditionalMutations, action)
			last = action
		}
	}
	return merged, last
}

// mergeAddedColumns combines adjacent ADD COLUMN actions with matching guards.
//
// Takes last (*ast.SchemaChange) which holds the preceding change.
// Takes action (*ast.SchemaChange) which holds the next change to merge.
//
// Returns bool which reports whether the new columns were merged into last.
func mergeAddedColumns(last, action *ast.SchemaChange) bool {
	if last == nil {
		return false
	}
	previous, ok := last.Op.(*ast.AddColumn)
	if !ok {
		return false
	}
	added, ok := action.Op.(*ast.AddColumn)
	if !ok || previous.IfNotExists != added.IfNotExists {
		return false
	}
	previous.Columns = append(previous.Columns, added.Columns...)
	return true
}

// alterTableActions lists the words that open an ALTER TABLE action, PostgreSQL's and
// CockroachDB's. An action opening with any other word is left for the statement-end
// check to refuse.
var alterTableActions = []string{
	"ADD", keywordDROP, keywordALTER, "RENAME", keywordSET, "RESET", "ATTACH", "DETACH", "OWNER", "ENABLE",
	"DISABLE", "FORCE", "NO", "CLUSTER", "INHERIT", "OF", keywordNOT, "REPLICA", "VALIDATE", "OPTIONS",
	"CONFIGURE", "PARTITION", "SPLIT", "UNSPLIT", "SCATTER", "RELOCATE", "EXPERIMENTAL_AUDIT", "INJECT",
}

// parseAlterTableAction parses a single ALTER TABLE action (ADD COLUMN, DROP, ALTER
// COLUMN, RENAME, SET, ATTACH PARTITION, DETACH PARTITION).
//
// parseAlterTable uses this to loop over comma-separated actions.
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the action, or nil when no recognised action
// follows.
// Returns error when the action sub-clause fails to parse.
func (p *parser) parseAlterTableAction(
	engine *Dialect, schema, tableName string,
) (*ast.SchemaChange, error) {
	if p.MatchKeyword("ADD") {
		return p.parseAlterTableAdd(engine, schema, tableName)
	}
	if p.MatchKeyword(keywordDROP) {
		return p.parseAlterTableDrop(schema, tableName)
	}
	if p.IsKeyword(keywordALTER) && p.Peek().IsKeyword(tokenIdentifier, keywordPRIMARY) &&
		p.PeekAt(2).IsKeyword(tokenIdentifier, keywordKEY) {
		if !p.InlineIndexElements {
			return nil, p.syntaxError("PostgreSQL has no ALTER PRIMARY KEY; drop the primary key and add another")
		}
		return p.parseAlterPrimaryKey(schema, tableName)
	}
	if p.MatchKeyword("ALTER") {
		return p.parseAlterTableAlterColumn(engine, schema, tableName)
	}
	if p.MatchKeyword("RENAME") {
		return p.parseAlterTableRename(schema, tableName)
	}
	if p.MatchKeyword(keywordSET) {
		return p.parseAlterTableSet(schema, tableName)
	}
	if p.IsKeyword("ATTACH", "DETACH") && p.Peek().IsKeyword(tokenIdentifier, "PARTITION") {
		return p.parseAlterTablePartition(schema, tableName)
	}
	return nil, nil
}

// parseAlterPrimaryKey parses an ALTER PRIMARY KEY USING COLUMNS (...) action, which
// gives the table another primary key where the flavour reads index options, and the
// index parameters that may follow its column list.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which adds the new primary key.
// Returns error when USING COLUMNS or the column list is missing or malformed.
func (p *parser) parseAlterPrimaryKey(schema, tableName string) (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordALTER, keywordPRIMARY, keywordKEY, keywordUSING, "COLUMNS"); err != nil {
		return nil, err
	}
	columns, err := p.parsePostgresColumnList()
	if err != nil {
		return nil, err
	}
	if err := p.skipIndexParameters(); err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.AddConstraint{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		PrimaryKey:       columns,
		IndexScope:       p.indexNameScope(),
		ConstraintName:   "",
		Check:            "",
		Constraints:      nil,
		ReadingClauses:   nil,
		IfNotExists:      false,
		FromDefinition:   false,
	}), nil
}

// parseAlterTablePartition parses an ATTACH PARTITION or DETACH PARTITION action.
//
// It records the changed parent relationship while leaving non-catalogue options for the
// caller to skip.
//
// Takes schema (string) which is the schema name of the partitioned table.
// Takes tableName (string) which is the partitioned table's name.
//
// Returns *ast.SchemaChange which attaches or detaches the partition.
// Returns error when the partition's name is missing.
func (p *parser) parseAlterTablePartition(schema, tableName string) (*ast.SchemaChange, error) {
	detach := p.IsKeyword("DETACH")
	p.Advance()
	p.Advance()
	if p.IsKeyword(keywordFOR, keywordDEFAULT) {
		return nil, p.syntaxError("expected the name of the partition")
	}
	partitionSchema, partitionName, err := p.requireRelationName()
	if err != nil {
		return nil, err
	}
	link := ast.PartitionLink{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Partition:        sqlmodel.TableName{Schema: partitionSchema, Name: partitionName},
	}
	if detach {
		return ast.NewSchemaChange(&ast.DetachPartition{PartitionLink: link}), nil
	}
	return ast.NewSchemaChange(&ast.AttachPartition{PartitionLink: link}), nil
}

// parseAlterTableAdd parses an ALTER TABLE ... ADD action.
//
// Takes engine (*Dialect) which supplies type-resolution context.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the add mutation.
// Returns error when the added column or constraint fails to parse.
func (p *parser) parseAlterTableAdd(
	engine *Dialect, schema, tableName string,
) (*ast.SchemaChange, error) {
	if p.isPostgresTableConstraint() {
		primaryKey, constraint, constraintError := p.parsePostgresTableConstraint()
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
			IndexScope:       p.indexNameScope(),
			ConstraintName:   "",
			Check:            "",
			ReadingClauses:   nil,
			IfNotExists:      false,
			FromDefinition:   false,
		})
		mutation.AdditionalMutations = keyColumnsNotNull(schema, tableName, primaryKey)
		return mutation, nil
	}
	p.MatchKeyword(keywordCOLUMN)
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	column, keys, columnError := p.parsePostgresColumnDefinition(engine)
	if columnError != nil {
		return nil, columnError
	}
	mutation := ast.NewSchemaChange(&ast.AddColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Columns:          []sqlmodel.Column{column},
		IfNotExists:      ifNotExists,
		KeyNames:         nil,
		AttributeNames:   nil,
		ReadingClauses:   nil,
		Placement:        ast.Placement{},
	})
	if keys.primaryKey || len(keys.constraints) > 0 {
		var primaryKey []string
		if keys.primaryKey {
			primaryKey = []string{column.Name}
		}
		mutation.AdditionalMutations = []*ast.SchemaChange{ast.NewSchemaChange(&ast.AddConstraint{
			AlterTableTarget: ast.AlterTable(schema, tableName),
			Constraints:      keys.constraints,
			PrimaryKey:       primaryKey,
			IndexScope:       p.indexNameScope(),
			ConstraintName:   "",
			Check:            "",
			ReadingClauses:   nil,
			IfNotExists:      false,
			FromDefinition:   false,
		})}
	}
	return mutation, nil
}

// parseAlterTableDrop parses an ALTER TABLE ... DROP action.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the dropped item name fails to parse.
func (p *parser) parseAlterTableDrop(schema, tableName string) (*ast.SchemaChange, error) {
	if p.MatchKeyword(keywordCONSTRAINT) {
		ifConstraintExists, err := p.MatchIfExists()
		if err != nil {
			return nil, err
		}
		constraintName, nameError := p.parseIdentifierOrKeyword()
		if nameError != nil {
			return nil, nameError
		}
		cascade := p.MatchKeyword(keywordCASCADE)
		p.MatchKeyword(keywordRESTRICT)
		return ast.NewSchemaChange(&ast.DropConstraint{
			AlterTableTarget:   ast.AlterTable(schema, tableName),
			Name:               constraintName,
			IfConstraintExists: ifConstraintExists,
			Cascade:            cascade,
			PrimaryKey:         false,
		}), nil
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
	mutation := ast.NewSchemaChange(&ast.DropColumn{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		Name:             columnName,
		Indexes:          ast.ColumnIndexesDrop,
		IfColumnExists:   ifColumnExists,
		Cascade:          p.MatchKeyword(keywordCASCADE),
		NestedPrefix:     "",
	})
	p.MatchKeyword(keywordRESTRICT)
	return mutation, nil
}

// parseAlterTableAlterColumn records column type, nullability and default changes.
//
// Other ALTER COLUMN actions are consumed but do not change the catalogue.
//
// Takes engine (*Dialect) which normalises the type a TYPE action names.
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the alter mutation.
// Returns error when the column name fails to parse.
func (p *parser) parseAlterTableAlterColumn(engine *Dialect, schema, tableName string) (*ast.SchemaChange, error) {
	p.MatchKeyword(keywordCOLUMN)
	columnName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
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
	case p.IsKeyword(keywordSET) && p.Peek().IsKeyword(tokenIdentifier, keywordNOT):
		p.Advance()
		p.Advance()
		p.MatchKeyword(keywordNULL)
		change.Action = ast.SetNullability(false)
	case p.IsKeyword(keywordDROP) && p.Peek().IsKeyword(tokenIdentifier, keywordNOT):
		p.Advance()
		p.Advance()
		p.MatchKeyword(keywordNULL)
		change.Action = ast.SetNullability(true)
	case p.IsKeyword(keywordSET) && p.Peek().IsKeyword(tokenIdentifier, keywordDEFAULT):
		change.Action = ast.SetDefault(true)
	case p.IsKeyword(keywordDROP) && p.Peek().IsKeyword(tokenIdentifier, keywordDEFAULT):
		change.Action = ast.SetDefault(false)
	case p.IsKeyword(keywordSET) && p.Peek().IsKeyword(tokenIdentifier, "DATA"):
		p.Advance()
		p.Advance()
		if err := p.requireKeyword(keywordTYPE); err != nil {
			return nil, err
		}
		sqlType, arrayDimensions := p.parseStoredColumnType(engine)
		change.Action = ast.ColumnType(columnName, sqlType, arrayDimensions)
	case p.MatchKeyword(keywordTYPE):
		sqlType, arrayDimensions := p.parseStoredColumnType(engine)
		change.Action = ast.ColumnType(columnName, sqlType, arrayDimensions)
	}
	p.skipToActionEnd()
	return ast.NewSchemaChange(change), nil
}

// skipAlterActions consumes ALTER actions the catalogue does not follow, separated by
// commas, each opening with one of the words given. A word that opens none is left for
// the statement-end check to refuse.
//
// Takes words (...string) which are the words that open an action.
func (p *parser) skipAlterActions(words ...string) {
	for p.IsKeyword(words...) {
		p.Advance()
		p.skipToActionEnd()
		if p.Current().Kind != tokenComma {
			return
		}
		p.Advance()
	}
}

// skipToActionEnd advances past the rest of an ALTER TABLE action, to the comma that
// starts the next action, outside any parentheses, or to the end of the statement.
func (p *parser) skipToActionEnd() {
	for !p.AtEnd() && p.Current().Kind != tokenComma && p.Current().Kind != tokenSemicolon && p.Current().Kind != tokenEOF {
		if p.Current().Kind == tokenLeftParen {
			if p.requireSkipParenthesised() != nil {
				return
			}
			continue
		}
		p.Advance()
	}
}

// parseAlterTableRename parses an ALTER TABLE ... RENAME action.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the rename mutation.
// Returns error when a renamed name fails to parse.
func (p *parser) parseAlterTableRename(schema, tableName string) (*ast.SchemaChange, error) {
	if p.MatchKeyword(keywordCONSTRAINT) {
		return p.parseRenameConstraint(schema, tableName)
	}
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
			NewName:    newName,
			IndexScope: p.indexNameScope(),
		}), nil
	}

	p.MatchKeyword(keywordCOLUMN)
	oldName, oldError := p.parseIdentifierOrKeyword()
	if oldError != nil {
		return nil, oldError
	}
	if err := p.requireKeyword("TO"); err != nil {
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

// parseRenameConstraint parses the old name, TO and the new name of a RENAME CONSTRAINT.
// CockroachDB takes a rename to the constraint's own name as changing nothing.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which renames the constraint.
// Returns error when a name or TO is missing.
func (p *parser) parseRenameConstraint(schema, tableName string) (*ast.SchemaChange, error) {
	oldName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	if err := p.requireKeyword("TO"); err != nil {
		return nil, err
	}
	newName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	if p.CockroachDBClauses && oldName == newName {
		return nil, nil
	}
	return ast.NewSchemaChange(&ast.RenameConstraint{
		AlterTableTarget: ast.AlterTable(schema, tableName),
		From:             oldName, To: newName, IndexScope: p.indexNameScope(),
	}), nil
}

// parseAlterTableSet parses an ALTER TABLE ... SET action.
//
// Takes schema (string) which is the schema name of the target table.
// Takes tableName (string) which is the target table name.
//
// Returns *ast.SchemaChange which describes the set mutation, or nil when no recognised
// SET sub-clause is present.
// Returns error when the new schema name fails to parse or a parenthesised option list is
// unbalanced.
func (p *parser) parseAlterTableSet(schema, tableName string) (*ast.SchemaChange, error) {
	if p.MatchKeyword(keywordSCHEMA) {
		newSchema, schemaError := p.parseIdentifierOrKeyword()
		if schemaError != nil {
			return nil, schemaError
		}
		return ast.NewSchemaChange(&ast.MoveRelation{
			AlteredRelation: ast.AlteredRelation{
				AlterTableTarget: ast.AlterTable(schema, tableName),
				TargetKind:       ast.ObjectKindAny,
			},
			NewSchema: newSchema,
		}), nil
	}

	if p.Current().Kind == tokenLeftParen {
		return nil, p.requireSkipParenthesised()
	}
	return nil, nil
}

// parseCreateIndex parses a CREATE INDEX statement, and where the flavour has them, as
// CockroachDB does, CREATE INVERTED INDEX and CREATE VECTOR INDEX, whose indexes are
// named and hinted as any other.
//
// Returns *ast.SchemaChange which describes the index mutation.
// Returns error when the index or table name fails to parse.
func (p *parser) parseCreateIndex() (*ast.SchemaChange, error) {
	if err := p.requireKeyword(keywordCREATE); err != nil {
		return nil, err
	}

	unique := p.MatchKeyword(keywordUNIQUE)
	if !unique && p.InlineIndexElements && !p.MatchKeyword("INVERTED") {
		p.MatchKeyword("VECTOR")
	}

	if err := p.requireKeyword("INDEX"); err != nil {
		return nil, err
	}

	p.MatchKeyword("CONCURRENTLY")

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	indexName, schema, tableName, err := p.parseCreateIndexTarget()
	if err != nil {
		return nil, err
	}

	columns, elements, err := p.parseIndexElements()
	if err != nil {
		return nil, err
	}
	if indexName != "" {
		elements = nil
	}
	if err := p.parseCreateIndexOptions(); err != nil {
		return nil, err
	}

	return ast.NewSchemaChange(&ast.CreateIndex{
		Table:          sqlmodel.TableName{Schema: schema, Name: tableName},
		Index:          ast.NewIndex(indexName, columns, unique, false),
		Elements:       elements,
		IndexScope:     p.indexNameScope(),
		IfNotExists:    ifNotExists,
		ReadingClauses: nil,
	}), nil
}

// parseCreateIndexTarget parses the part of a CREATE INDEX from the index's optional name
// to the table it indexes, with ONLY and an access method.
//
// Returns indexName (string) which is the index's name, or empty when it has none.
// Returns schema (string) which is the indexed table's schema, if written.
// Returns tableName (string) which is the indexed table's name.
// Returns err (error) when a name fails to parse or ON is missing.
func (p *parser) parseCreateIndexTarget() (indexName, schema, tableName string, err error) {
	if !p.IsKeyword(keywordON) {
		indexName, err = p.parseIdentifierOrKeyword()
		if err != nil {
			return "", "", "", err
		}
	}

	if err := p.requireKeyword(keywordON); err != nil {
		return "", "", "", err
	}

	p.MatchKeyword("ONLY")

	schema, tableName, err = p.parseRelationName()
	if err != nil {
		return "", "", "", err
	}

	if p.MatchKeyword(keywordUSING) {
		p.Advance()
	}
	return indexName, schema, tableName, nil
}

// parseCreateIndexOptions consumes supported CREATE INDEX clauses following the index
// keys.
//
// An unrecognised clause is left for the statement-end check.
//
// Returns error when a parenthesised list is unbalanced or malformed, TABLESPACE has no
// name, or WHERE has no condition.
func (p *parser) parseCreateIndexOptions() error {
	var sharding keySharding
	for {
		consumed, err := p.parseFlavourIndexOption(&sharding)
		if err != nil {
			return err
		}
		if consumed || (p.CockroachDBClauses && p.matchIndexVisibility()) {
			continue
		}
		more, err := p.parseCommonIndexOption()
		if err != nil || !more {
			return err
		}
	}
}

// parseCommonIndexOption consumes one of the CREATE INDEX clauses every flavour takes,
// which are INCLUDE (...), NULLS [NOT] DISTINCT, WITH (...), TABLESPACE name or a WHERE
// predicate, and COVERING (...) where the flavour allows it.
//
// Returns bool which is true when a clause was consumed and another may follow.
// Returns error when a parenthesised list is unbalanced or malformed, TABLESPACE has no
// name, or WHERE has no condition.
func (p *parser) parseCommonIndexOption() (bool, error) {
	switch {
	case (p.IsKeyword("INCLUDE") || (p.CockroachDBClauses && p.IsKeyword("COVERING")) || p.IsKeyword(keywordWITH)) &&
		p.Peek().Kind == tokenLeftParen:
		p.Advance()
		if err := p.requireSkipParenthesised(); err != nil {
			return false, err
		}
	case p.IsKeyword(keywordNULLS):
		start := p.Position
		p.skipNullsDistinct()
		if p.Position == start {
			return false, nil
		}
	case p.MatchKeyword("TABLESPACE"):
		if _, err := p.requireIdentifierOrKeyword(); err != nil {
			return false, err
		}
	case p.MatchKeyword(keywordWHERE):
		if p.AtEnd() {
			return false, p.syntaxError("expected a condition")
		}
		p.parseExpression()
	default:
		return false, nil
	}
	return true, nil
}

// matchIndexVisibility consumes VISIBLE, NOT VISIBLE or INVISIBLE, which set whether the
// planner uses an index.
//
// Returns bool which is true when one was consumed.
func (p *parser) matchIndexVisibility() bool {
	if p.IsKeyword(keywordNOT) && p.Peek().IsKeyword(tokenIdentifier, "VISIBLE") {
		p.Advance()
		p.Advance()
		return true
	}
	return p.MatchKeyword("VISIBLE") || p.MatchKeyword("INVISIBLE")
}

// indexNameScope returns the namespace the engine gives the name of an index, and of the
// index behind a primary key or unique constraint. It is the table's on CockroachDB and
// the schema's relations on PostgreSQL.
//
// Returns ast.IndexNameScope which is the namespace.
func (p *parser) indexNameScope() ast.IndexNameScope {
	if p.TableScopedIndexNames {
		return ast.IndexNamesInTable
	}
	return ast.IndexNamesInRelations
}

// parseDropIndex parses a DROP INDEX statement.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the index name fails to parse.
func (p *parser) parseDropIndex() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordDROP, "INDEX"); err != nil {
		return nil, err
	}

	p.MatchKeyword("CONCURRENTLY")

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	return p.parseDropTargets(func() (*ast.SchemaChange, error) { return p.parseDropIndexTarget(ifExists) }, false)
}

// parseDropIndexTarget parses one index a DROP INDEX names. Where index names are local
// to each table, the name may be written table@index.
//
// Takes ifExists (bool) which is true when the statement says IF EXISTS.
//
// Returns *ast.SchemaChange which drops the index.
// Returns error when the name fails to parse.
func (p *parser) parseDropIndexTarget(ifExists bool) (*ast.SchemaChange, error) {
	schema, indexName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}
	table := ""
	if p.TableScopedIndexNames && p.Current().Raw == "@" {
		p.Advance()
		table = indexName
		indexName, err = p.parseIdentifierOrKeyword()
		if err != nil {
			return nil, err
		}
	}
	return ast.NewSchemaChange(&ast.DropIndex{
		Index:     sqlmodel.TableName{Schema: schema, Name: indexName},
		Table:     sqlmodel.TableName{Schema: schema, Name: table},
		DropGuard: ast.DropGuard{IfExists: ifExists},
	}), nil
}

// parseComment parses a COMMENT ON statement.
//
// Takes protectedArray (string) which names an observed system array that refuses
// comments.
//
// Returns *ast.SchemaChange which describes the comment mutation.
// Returns error when the target identifier fails to parse.
func (p *parser) parseComment(protectedArray string) (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence("COMMENT", keywordON); err != nil {
		return nil, err
	}

	mutation := &ast.Comment{}

	if parseError := p.parseCommentTarget(mutation, protectedArray); parseError != nil {
		return nil, parseError
	}

	mutation.Text = p.parseCommentValue()

	return ast.NewSchemaChange(mutation), nil
}

// parseCommentTarget dispatches to the parser for the target object type.
//
// Takes mutation (*ast.Comment) which is populated with the parsed target.
// Takes protectedArray (string) which names an observed system array that refuses
// comments.
//
// Returns error when the target name fails to parse.
func (p *parser) parseCommentTarget(mutation *ast.Comment, protectedArray string) error {
	if p.MatchKeyword(keywordTABLE) {
		mutation.On = ast.ObjectKindTable
		return p.parseCommentOnTable(mutation)
	}
	if p.MatchKeyword(keywordCOLUMN) {
		return p.parseCommentOnColumn(mutation)
	}
	if p.MatchKeyword(keywordTYPE) {
		return p.parseCommentOnType(mutation, protectedArray)
	}
	if p.MatchKeyword("FUNCTION") {
		return p.parseCommentOnFunction(mutation)
	}
	if p.MatchKeyword(keywordSCHEMA) {
		return p.parseCommentOnSchema(mutation)
	}
	if p.IsKeyword(keywordMATERIALIZED) && p.Peek().IsKeyword(tokenIdentifier, keywordVIEW) {
		p.Advance()
		p.Advance()
		mutation.On = ast.ObjectKindMaterializedView
		return p.parseCommentOnTable(mutation)
	}
	if p.MatchKeyword(keywordVIEW) {
		mutation.On = ast.ObjectKindView
		return p.parseCommentOnTable(mutation)
	}
	for !p.AtEnd() && !p.IsKeyword("IS") {
		p.Advance()
	}
	return nil
}

// parseCommentOnTable parses the target of COMMENT ON TABLE, VIEW or MATERIALIZED VIEW, a
// relation the catalogue finds among its tables or its views, as the statement says.
//
// Takes mutation (*ast.Comment) which is populated with the schema and relation names.
//
// Returns error when the schema-qualified name fails to parse.
func (p *parser) parseCommentOnTable(mutation *ast.Comment) error {
	schema, tableName, nameError := p.parseRelationName()
	if nameError != nil {
		return nameError
	}
	mutation.Object.Schema = schema
	mutation.Object.Name = tableName
	return nil
}

// parseCommentOnColumn parses COMMENT ON COLUMN target metadata.
//
// Takes mutation (*ast.Comment) which is populated with the schema, table, and column
// names.
//
// Returns error when an identifier fails to parse.
func (p *parser) parseCommentOnColumn(mutation *ast.Comment) error {
	parts, err := dialectkit.ReadQualifiedName(&p.Cursor, tokenDot, p.parseIdentifierOrKeyword, func(count int) bool { return count < maxCommentColumnParts })
	if err != nil {
		return err
	}
	if parts.Len() < minCommentColumnParts {
		return p.syntaxError("expected a column qualified by its table")
	}
	relation := parts.Parent()
	if p.CrossDatabaseRelations && relation.Len() == dialectkit.CatalogueRelationParts && p.syntax.unmodelled == nil {
		p.syntax.unmodelled = relation.Unmodelled(p.source)
	}
	mutation.Object.Schema, mutation.Object.Name = relation.LocalPair()
	mutation.Column = parts.Part(parts.Len() - 1).Value
	return nil
}

// parseCommentOnType reads a PostgreSQL type expression or a CockroachDB object name. For
// an unqualified CockroachDB built-in, replay determines whether search_path selects a
// user type with the same name.
//
// Takes mutation (*ast.Comment) which is populated with the schema and type names.
// Takes protectedArray (string) which names an observed system array that refuses
// comments.
//
// Returns error for a malformed target or a qualified CockroachDB built-in.
func (p *parser) parseCommentOnType(mutation *ast.Comment, protectedArray string) error {
	start := p.Position
	nameToken := p.Current()
	parts, err := p.writtenQualifiedName()
	if err != nil {
		return err
	}
	if parts.Len() == dialectkit.CatalogueRelationParts {
		if !p.CockroachDBClauses {
			p.parseArrayDimensions()
		}
		p.unanalysedParts = append(p.unanalysedParts, dialectkit.UnresolvedTypeComment(p.source, p.Tokens[start:p.Position]))
		return nil
	}
	schema, name := parts.LocalPair()
	quoted := parts.Part(parts.Len() - 1).Quoted
	mutation.On = ast.ObjectKindType
	mutation.Object = sqlmodel.TableName{Schema: schema, Name: name}
	if p.CockroachDBClauses {
		mutation.SchemaQualifiedType = parts.Len() == 2
		var message string
		switch {
		case protectedArray != "" && name == protectedArray && (schema == "" || schema == catalogueSchema):
			message = "cannot modify implicit array type " + catalogueSchema + "." + name
		case (schema == "" || systemSchema(schema)) && p.types.resolveName(name, quoted, nil).Category != sqlmodel.TypeCategoryUnknown:
			message = fmt.Sprintf("CockroachDB cannot comment on the built-in type %s", name)
		default:
			return nil
		}
		refusal := dialectkit.NewParseError(nameToken, message)
		if schema != "" {
			return p.recordSyntaxError(refusal)
		}
		mutation.BuiltinType = &ast.BuiltinTypeComment{Schema: catalogueSchema, Refusal: refusal, CatalogArray: name == protectedArray}
		return nil
	}

	p.parsePostgresTypeComment(mutation, quoted)
	return nil
}

// parsePostgresTypeComment reads the same modifiers, time-zone qualifiers and array
// bounds as a column declaration. An SQL type keyword names the built-in even when a
// user-defined type with the same spelling appears first.
//
// Takes mutation (*ast.Comment) which receives the resolved type target.
// Takes quoted (bool) which reports whether the type name was quoted.
func (p *parser) parsePostgresTypeComment(mutation *ast.Comment, quoted bool) {
	target := &mutation.Object
	if target.Schema == "" && !quoted {
		name := p.postgresCommentTypeName(target.Name)
		if p.postgresTypeKeyword(name) {
			p.parseColumnTypeModifiers(name, false, "")
			target.Name = p.consumeTypeNameSuffix(name)
			if target.Name == "integer" {
				target.Name = builtinTypeMap[name].EngineName
			}
			target.Schema = catalogueSchema
		}
	}
	if target.Schema == "" && postgresCatalogTypeName(target.Name) {
		mutation.BuiltinType = &ast.BuiltinTypeComment{Schema: catalogueSchema, Refusal: nil, CatalogArray: target.Name == "_int4"}
	}
	mutation.ArrayType = p.parseArrayDimensions() > 0
}

// postgresCommentTypeName recognises the SQL character type spellings as well as the
// multiword names shared with column declarations.
//
// Takes first (string) which is the first word of the type name.
//
// Returns string which is the canonical type spelling.
func (p *parser) postgresCommentTypeName(first string) string {
	if first == "national" && p.IsKeyword("CHARACTER", "CHAR") {
		p.Advance()
		first = "character"
	}
	if first == "nchar" || first == "char" {
		first = "character"
	}
	return p.consumeMultiWordType(first)
}

// postgresTypeKeyword reports whether a PostgreSQL SQL type spelling names a built-in
// directly. Ordinary type identifiers, including int4 and bool, are looked up through
// search_path.
//
// Takes name (string) which is the lower-case type spelling.
//
// Returns bool which is true when the spelling names a built-in directly.
func (p *parser) postgresTypeKeyword(name string) bool {
	switch name {
	case "json":
		return p.jsonTypeKeyword
	case "int", "integer", "smallint", "bigint", "real", "float", "double precision",
		"decimal", "dec", "numeric", "boolean", "bit", "bit varying", "character",
		"character varying", "varchar", "timestamp", "time", "interval":
		return true
	default:
		return false
	}
}

// postgresCatalogTypeName reports whether an ordinary identifier is known to name a type
// in pg_catalog. The type resolver also recognises SQL aliases, serial column shorthands,
// and the extension-owned citext type.
//
// Takes name (string) which is the unqualified type identifier.
//
// Returns bool which is true when the identifier names a pg_catalog type.
func postgresCatalogTypeName(name string) bool {
	if name == "bpchar" || name == "_int4" {
		return true
	}
	known, ok := builtinTypeMap[name]
	return ok && known.EngineName == name && name != "citext"
}

// parseCommentOnFunction parses COMMENT ON FUNCTION target metadata.
//
// A function that is not built in is marked for the catalogue to find, as the engine
// refuses a comment on a function it does not hold. CockroachDB refuses a comment on a
// built-in function too, so there every function is marked.
//
// Takes mutation (*ast.Comment) which is populated with the function signature and
// schema.
//
// Returns error when the schema-qualified name fails to parse or the argument list is
// unbalanced.
func (p *parser) parseCommentOnFunction(mutation *ast.Comment) error {
	schema, functionName, nameError := p.parseSchemaQualifiedName()
	if nameError != nil {
		return nameError
	}
	mutation.Object.Schema = schema
	mutation.Object.Name = functionName
	mutation.On = ast.ObjectKindFunction
	builtin := systemSchema(schema) || p.functions != nil && len(p.functions.Functions[strings.ToLower(functionName)]) > 0
	if !builtin || p.CockroachDBClauses {
		mutation.RequireObject = true
	}
	if p.Current().Kind == tokenLeftParen {
		return p.requireSkipParenthesised()
	}
	return nil
}

// parseCommentOnSchema parses COMMENT ON SCHEMA target metadata. A schema that is not a
// system schema is marked for the catalogue to find, as the engine refuses a comment on a
// schema it does not hold.
//
// Takes mutation (*ast.Comment) which is populated with the schema name.
//
// Returns error when the schema identifier fails to parse.
func (p *parser) parseCommentOnSchema(mutation *ast.Comment) error {
	schemaName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return nameError
	}
	mutation.Object.Name = schemaName
	mutation.On = ast.ObjectKindSchema
	if !systemSchema(schemaName) {
		mutation.RequireObject = true
	}
	return nil
}

// systemSchema reports whether a schema is one the engine or an extension it ships with
// keeps for itself, which the catalogue does not hold. PostgreSQL reserves names starting
// pg_ and information_schema, CockroachDB adds crdb_internal, and TimescaleDB its own.
//
// Takes name (string) which is the schema's name.
//
// Returns bool which is true for a system schema.
func systemSchema(name string) bool {
	lowered := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lowered, "pg_"), strings.HasPrefix(lowered, "_timescaledb_"), strings.HasPrefix(lowered, "timescaledb_"):
		return true
	default:
		return lowered == "information_schema" || lowered == "crdb_internal" || lowered == "toolkit_experimental"
	}
}

// parseCommentValue consumes the IS '...' or IS NULL trailing value clause. The comment
// may be written as any string constant, whether plain, E'...' with escapes, or
// dollar-quoted.
//
// Returns string which is the comment, or empty for IS NULL, which removes it.
func (p *parser) parseCommentValue() string {
	if !p.MatchKeyword("IS") {
		return ""
	}
	if kind := p.Current().Kind; kind == tokenString || kind == tokenEscapeString || kind == tokenDollarString {
		comment := p.Current().Value
		p.Advance()
		return comment
	}
	p.MatchKeyword(keywordNULL)
	return ""
}

// flattenMutations lists a mutation followed by its additional mutations, each with none
// of its own, so a statement can carry them all on its first mutation.
//
// Takes mutation (*ast.SchemaChange) which is the mutation, or nil.
//
// Returns []*ast.SchemaChange which holds the mutations in order, or nil.
func flattenMutations(mutation *ast.SchemaChange) []*ast.SchemaChange {
	if mutation == nil {
		return nil
	}
	mutations := append([]*ast.SchemaChange{mutation}, mutation.AdditionalMutations...)
	mutation.AdditionalMutations = nil
	return mutations
}

// namedPrimaryKey records a primary key the migration names, so dropping the constraint
// by name drops the key.
//
// Takes name (string) which is the constraint's name, or empty.
// Takes columns ([]string) which are the key's columns.
//
// Returns *sqlmodel.Constraint which is nil for an unnamed key.
func namedPrimaryKey(name string, columns []string) *sqlmodel.Constraint {
	if name == "" || len(columns) == 0 {
		return nil
	}
	return &sqlmodel.Constraint{Name: name, Kind: sqlmodel.ConstraintPrimaryKey, Columns: slices.Clone(columns),
		ForeignTable: "", ForeignColumns: nil, Origin: sqlmodel.MigrationOrigin{}}
}

// parseTableNotNull parses a NOT NULL column table constraint, which PostgreSQL 18 takes
// in CREATE TABLE and ALTER TABLE ADD.
//
// Takes constraintName (string) which optionally names the constraint.
//
// Returns *sqlmodel.Constraint which keeps the column from holding NULL.
// Returns error when the column's name is missing.
func (p *parser) parseTableNotNull(constraintName string) (*sqlmodel.Constraint, error) {
	p.Advance()
	p.Advance()
	column, err := p.requireIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	return &sqlmodel.Constraint{Name: constraintName, Kind: sqlmodel.ConstraintNotNull, Columns: []string{column}, ForeignTable: "",
		ForeignColumns: nil, Origin: sqlmodel.MigrationOrigin{}}, nil
}

// isPostgresTableConstraint reports whether the current token starts a table-level
// constraint clause. A delimited identifier never does, so a column named "check" stays a
// column.
//
// Returns bool which is true for any recognised table-level keyword.
func (p *parser) isPostgresTableConstraint() bool {
	switch {
	case p.IsKeyword(keywordCONSTRAINT, keywordCHECK, "EXCLUDE"):
		return true
	case p.namedNotNull && p.IsKeyword(keywordNOT):
		return p.Peek().IsKeyword(tokenIdentifier, keywordNULL)
	case p.IsKeyword(keywordPRIMARY):
		return p.Peek().IsKeyword(tokenIdentifier, keywordKEY)
	case p.IsKeyword(keywordFOREIGN):
		return p.Peek().IsKeyword(tokenIdentifier, keywordKEY)
	case p.IsKeyword(keywordUNIQUE):
		return p.Peek().Kind == tokenLeftParen || p.Peek().IsKeyword(tokenIdentifier, keywordNULLS)
	default:
		return false
	}
}
