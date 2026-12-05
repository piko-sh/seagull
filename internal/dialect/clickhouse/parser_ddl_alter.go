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

const (
	// keywordIndex marks the INDEX sub-target of an ALTER TABLE action.
	keywordIndex = "INDEX"

	// keywordProjection marks the PROJECTION sub-target of an ALTER TABLE action.
	keywordProjection = "PROJECTION"

	// keywordStatistics marks the STATISTICS sub-target of an ALTER TABLE action.
	keywordStatistics = "STATISTICS"

	// keywordConstraint marks the CONSTRAINT sub-target of an ALTER TABLE action.
	keywordConstraint = "CONSTRAINT"

	// keywordType marks the TYPE keyword that precedes an index or statistic type.
	keywordType = "TYPE"

	// keywordRefresh marks the REFRESH sub-target of a MODIFY action.
	keywordRefresh = "REFRESH"

	// keywordEvery marks the EVERY interval keyword of a refresh policy.
	keywordEvery = "EVERY"

	// keywordAfter marks the AFTER interval keyword of a refresh policy.
	keywordAfter = "AFTER"

	// keywordSQL marks the SQL keyword used by the SQL SECURITY clause.
	keywordSQL = "SQL"

	// keywordDefiner marks the DEFINER sub-target of a MODIFY action.
	keywordDefiner = "DEFINER"

	// keywordPartition marks the PARTITION keyword of a partition operation.
	keywordPartition = "PARTITION"

	// keywordPart marks the PART keyword of a part-level partition operation.
	keywordPart = "PART"

	// keywordFrom marks the FROM keyword of a partition move or fetch operation.
	keywordFrom = "FROM"

	// keywordTo marks the TO keyword of a partition move operation.
	keywordTo = "TO"

	// keywordAttach marks the ATTACH keyword of a partition operation.
	keywordAttach = "ATTACH"

	// keywordDetach marks the DETACH keyword of a control operation (DETACH TABLE / VIEW /
	// DICTIONARY / DATABASE).
	keywordDetach = "DETACH"

	// keywordGranularity marks the GRANULARITY tail clause of an ADD INDEX action.
	//
	// It appears in `ALTER TABLE ... ADD INDEX ... TYPE ... GRANULARITY n`.
	keywordGranularity = "GRANULARITY"

	// keywordName marks the NAME keyword used by the `WITH NAME 'x'` backup-name modifier on
	// FREEZE / UNFREEZE partition operations.
	keywordName = "NAME"

	// keywordDetached marks the DETACHED prefix on `DROP DETACHED PARTITION` / `DROP
	// DETACHED PART`.
	keywordDetached = "DETACHED"

	// keywordWith marks the WITH keyword used by the `WITH NAME 'x'` backup-name tail and
	// `WITH FILL` LIMIT modifier.
	keywordWith = "WITH"

	// engineKeyColumnRemove identifies a removed column property in a MODIFY COLUMN action.
	engineKeyColumnRemove = "COLUMN_REMOVE"

	// engineKeyColumnModifyCmt identifies a column comment in a MODIFY COLUMN action.
	engineKeyColumnModifyCmt = "COLUMN_MODIFY_COMMENT"

	// engineKeyColumnResetSet identifies a reset setting name in a MODIFY COLUMN action.
	engineKeyColumnResetSet = "COLUMN_RESET_SETTING"

	// engineKeyMVRefreshKind is the EngineSpecific key holding a view refresh kind.
	engineKeyMVRefreshKind = "MV_REFRESH_KIND"

	// engineKeyMVRefreshInterval is the EngineSpecific key holding a refresh interval.
	engineKeyMVRefreshInterval = "MV_REFRESH_INTERVAL"

	// engineKeyMVRefreshOffset is the EngineSpecific key holding a view refresh offset.
	engineKeyMVRefreshOffset = "MV_REFRESH_OFFSET"

	// engineKeyMVRefreshAfter is the EngineSpecific key holding a view AFTER interval.
	engineKeyMVRefreshAfter = "MV_REFRESH_AFTER"

	// engineKeyMVSQLSecurity is the EngineSpecific key holding a view SQL security mode.
	engineKeyMVSQLSecurity = "MV_SQL_SECURITY"

	// engineKeyMVDefiner is the EngineSpecific key holding a view definer.
	engineKeyMVDefiner = "MV_DEFINER"
)

// parseAlterAddProjection captures the projection name and body of an `ALTER TABLE x ADD
// PROJECTION [IF NOT EXISTS] name (...)` clause.
//
// The operation retains the SELECT body as written tokens.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the added projection.
// Returns error when the projection name or body cannot be parsed.
func (p *parser) parseAlterAddProjection(database, table string) (*ast.SchemaChange, error) {
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	body, start := "", p.Position
	if p.Current().Kind == tokenLeftParen {
		captured, captureErr := p.captureParenthesisedBodyAsText()
		if captureErr != nil {
			return nil, captureErr
		}
		body = captured
	}
	return ast.NewSchemaChange(&ast.AddProjection{
		AddedTablePart: ast.AddedTablePart{
			AlterTableTarget: ast.AlterTable(database, table),
			Name:             name,
			Reads:            p.columnsReadBetween(start, p.Position),
			IfNotExists:      ifNotExists,
		},
		Query: body,
	}), nil
}

// parseAlterAddIndex captures the name, expression, type, and granularity of an `ALTER
// TABLE x ADD INDEX [IF NOT EXISTS] name expr TYPE indextype [GRANULARITY n]` clause.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the added skipping index.
// Returns error when the index name cannot be parsed, or no expression comes between it
// and TYPE.
func (p *parser) parseAlterAddIndex(database, table string) (*ast.SchemaChange, error) {
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	return p.parseSkippingIndexBody(database, table, name, ifNotExists)
}

// parseSkippingIndexBody reads the expression, type and granularity of a data-skipping
// index after its name, as ADD INDEX and CREATE INDEX write them.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
// Takes name (string) which is the index's name.
// Takes ifNotExists (bool) which is true when the statement said IF NOT EXISTS.
//
// Returns *ast.SchemaChange which describes the added skipping index.
// Returns error when no expression comes before TYPE, which ClickHouse refuses.
func (p *parser) parseSkippingIndexBody(database, table, name string, ifNotExists bool) (*ast.SchemaChange, error) {
	if p.IsKeyword(keywordType) && !p.Peek().IsKeyword(tokenIdentifier, keywordType) {
		return nil, dialectkit.NewParseError(p.Current(), "expected the index's expression before TYPE")
	}
	expressionStart := p.Position
	indexExpression := p.captureIndexExpressionText()
	if err := p.requireExpressionTokens(expressionStart, false); err != nil {
		return nil, err
	}
	indexType, indexGranularity := p.captureIndexTypeAndGranularity()
	return ast.NewSchemaChange(&ast.AddSkippingIndex{
		AddedTablePart: ast.AddedTablePart{
			AlterTableTarget: ast.AlterTable(database, table),
			Name:             name,
			Reads:            p.columnsReadBetween(expressionStart, p.Position),
			IfNotExists:      ifNotExists,
		},
		Expression:  indexExpression,
		Type:        indexType,
		Granularity: indexGranularity,
	}), nil
}

// captureIndexExpressionText reads the expression that follows an index name, stopping at
// TYPE, GRANULARITY, a top-level comma, or the end of input.
//
// Returns string which is the trimmed index expression text.
func (p *parser) captureIndexExpressionText() string {
	var builder strings.Builder
	depth := 0
	for !p.AtEnd() {
		current := p.Current()
		if depth == 0 && current.Kind == tokenIdentifier &&
			(current.IsKeyword(tokenIdentifier, keywordType) || current.IsKeyword(tokenIdentifier, keywordGranularity)) {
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

// captureIndexTypeAndGranularity reads the optional `TYPE name(...)` and `GRANULARITY n`
// tail of an ALTER TABLE ADD INDEX clause.
//
// Returns indexType (string) which is the captured index type, empty when absent.
// Returns indexGranularity (string) which is the captured granularity, empty when absent.
func (p *parser) captureIndexTypeAndGranularity() (indexType string, indexGranularity string) {
	for {
		switch {
		case p.MatchKeyword(keywordType):
			indexType = p.captureIndexTypeBody()
		case p.MatchKeyword(keywordGranularity):
			if p.Current().Kind == tokenNumber {
				indexGranularity = p.Current().Value
				p.Advance()
			}
		default:
			return indexType, indexGranularity
		}
	}
}

// captureIndexTypeBody reads the `name(args)` form following the `TYPE` keyword in an ADD
// INDEX clause.
//
// Returns string which is the trimmed index type with its argument body.
func (p *parser) captureIndexTypeBody() string {
	var builder strings.Builder
	if p.Current().Kind != tokenIdentifier {
		return ""
	}
	builder.WriteString(p.Current().Value)
	p.Advance()
	if p.Current().Kind != tokenLeftParen {
		return strings.TrimSpace(builder.String())
	}
	body, err := p.captureParenthesisedBodyAsText()
	if err != nil {
		return strings.TrimSpace(builder.String())
	}
	builder.WriteByte('(')
	builder.WriteString(body)
	builder.WriteByte(')')
	return strings.TrimSpace(builder.String())
}

// parseAlterAddConstraint captures the name and check body of an `ALTER TABLE x ADD
// CONSTRAINT [IF NOT EXISTS] name CHECK expr` clause.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the added constraint.
// Returns error when the constraint name cannot be parsed.
func (p *parser) parseAlterAddConstraint(database, table string) (*ast.SchemaChange, error) {
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	var check string
	var constraints []sqlmodel.Constraint
	switch {
	case p.MatchKeyword("CHECK"):
		check = p.consumeUntilTopLevelCommaAsText()
		constraints = append(constraints, *checkConstraint(name))
	case p.MatchKeyword("ASSUME"):
		p.consumeUntilTopLevelCommaAsText()
	default:
		return nil, dialectkit.NewParseError(p.Current(), "expected CHECK or ASSUME after the constraint's name")
	}
	mutation := ast.NewSchemaChange(&ast.AddConstraint{
		AlterTableTarget: ast.AlterTable(database, table),
		ConstraintName:   name,
		Constraints:      constraints,
		IfNotExists:      ifNotExists,
		Check:            check,
		PrimaryKey:       nil,
		ReadingClauses:   nil,
		IndexScope:       ast.IndexNamesInSchema,
		FromDefinition:   false,
	})
	return mutation, nil
}

// parseAlterAddStatistics captures the column list and statistic type list of an `ALTER
// TABLE x ADD STATISTICS [IF NOT EXISTS] col1[, col2, ...] TYPE type1[, type2, ...]`
// clause.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the added statistics.
// Returns error when the clause cannot be parsed.
func (p *parser) parseAlterAddStatistics(database, table string) (*ast.SchemaChange, error) {
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	columns, types := p.parseStatisticsColumnAndTypeLists()
	return ast.NewSchemaChange(&ast.AddStatistics{
		Table:         sqlmodel.TableName{Schema: database, Name: table},
		Columns:       columns,
		Types:         types,
		IfNotExists:   ifNotExists,
		ClusterClause: ast.ClusterClause{},
	}), nil
}

// parseStatisticsColumnAndTypeLists reads the `col[, col, ...] TYPE type[, type, ...]`
// body of an ADD or MODIFY STATISTICS clause.
//
// Returns columns ([]string) which are the parsed statistic column names.
// Returns types ([]string) which are the parsed statistic type names, empty when no TYPE
// clause is present.
func (p *parser) parseStatisticsColumnAndTypeLists() (columns, types []string) {
	columns = p.parseCommaSeparatedIdentifierList()
	if p.MatchKeyword(keywordType) {
		types = p.parseCommaSeparatedIdentifierList()
	}
	return columns, types
}

// parseCommaSeparatedIdentifierList reads a `name[, name, ...]` list where each entry is
// a bare identifier.
//
// Returns []string which are the parsed identifier names in order.
func (p *parser) parseCommaSeparatedIdentifierList() []string {
	var names []string
	for !p.AtEnd() {
		if p.Current().Kind != tokenIdentifier {
			break
		}
		if p.Current().IsKeyword(tokenIdentifier, keywordType) {
			break
		}
		names = append(names, p.Current().Value)
		p.Advance()
		if p.Current().Kind == tokenComma {
			p.Advance()
			continue
		}
		break
	}
	return names
}

// parseAlterDropProjection captures the name of a `DROP PROJECTION [IF EXISTS] name`
// clause.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the dropped projection.
// Returns error when the projection name cannot be parsed.
func (p *parser) parseAlterDropProjection(database, table string) (*ast.SchemaChange, error) {
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.DropProjection{DroppedTablePart: ast.DroppedTablePart{
		AlterTableTarget: ast.AlterTableTarget{
			Table:         sqlmodel.TableName{Schema: database, Name: table},
			IfExists:      ifExists,
			ClusterClause: ast.ClusterClause{},
			Only:          false,
		},
		Name:         name,
		IfPartExists: ifExists,
	}}), nil
}

// parseAlterDropIndex captures the name of a `DROP INDEX [IF EXISTS] name` clause.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the dropped skipping index.
// Returns error when the index name cannot be parsed.
func (p *parser) parseAlterDropIndex(database, table string) (*ast.SchemaChange, error) {
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	return droppedSkippingIndex(database, table, name, ifExists), nil
}

// droppedSkippingIndex returns the mutation that drops a data-skipping index, as DROP
// INDEX does.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
// Takes name (string) which is the index's name.
// Takes ifExists (bool) which is true when the statement said IF EXISTS of the index.
//
// Returns *ast.SchemaChange which describes the dropped skipping index.
func droppedSkippingIndex(database, table, name string, ifExists bool) *ast.SchemaChange {
	return ast.NewSchemaChange(&ast.DropSkippingIndex{DroppedTablePart: ast.DroppedTablePart{
		AlterTableTarget: ast.AlterTableTarget{
			Table:         sqlmodel.TableName{Schema: database, Name: table},
			IfExists:      ifExists,
			ClusterClause: ast.ClusterClause{},
			Only:          false,
		},
		Name:         name,
		IfPartExists: ifExists,
	}})
}

// parseAlterDropConstraint captures the name of a `DROP CONSTRAINT [IF EXISTS] name`
// clause.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the dropped constraint.
// Returns error when the constraint name cannot be parsed.
func (p *parser) parseAlterDropConstraint(database, table string) (*ast.SchemaChange, error) {
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	mutation := ast.NewSchemaChange(&ast.DropConstraint{
		AlterTableTarget: ast.AlterTableTarget{
			Table:         sqlmodel.TableName{Schema: database, Name: table},
			IfExists:      ifExists,
			ClusterClause: ast.ClusterClause{},
			Only:          false,
		},
		Name: name, IfConstraintExists: ifExists,
		PrimaryKey: false, Cascade: false})
	return mutation, nil
}

// parseAlterDropStatistics captures the column list of a `DROP STATISTICS [IF EXISTS]
// col1[, col2, ...]` clause.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the dropped statistics.
// Returns error when the clause cannot be parsed.
func (p *parser) parseAlterDropStatistics(database, table string) (*ast.SchemaChange, error) {
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	columns := p.parseCommaSeparatedIdentifierList()
	return ast.NewSchemaChange(&ast.DropStatistics{
		Table:         sqlmodel.TableName{Schema: database, Name: table},
		Columns:       columns,
		IfExists:      ifExists,
		ClusterClause: ast.ClusterClause{},
	}), nil
}

// parseAlterDropDetached recognises `DROP DETACHED PARTITION expr` and `DROP DETACHED
// PART expr`.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the dropped detached partition or part.
// Returns error when neither PART nor PARTITION follows DROP DETACHED.
func (p *parser) parseAlterDropDetached(database, table string) (*ast.SchemaChange, error) {
	isPart := p.MatchKeyword(keywordPart)
	if !isPart && !p.MatchKeyword(keywordPartition) {
		return nil, dialectkit.NewParseError(p.Current(), "expected PART or PARTITION after DROP DETACHED")
	}
	partition, err := p.readPartitionAction(database, table, keywordDrop, isPart)
	if err != nil {
		return nil, err
	}
	partition.Detached = true
	return ast.NewSchemaChange(partition), nil
}

// parseAlterModifyColumnAction handles `MODIFY COLUMN [IF EXISTS] name {type | REMOVE
// prop | MODIFY COMMENT 'text' | RESET SETTING name}` clauses.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the column modification.
// Returns error when the column name or sub-action cannot be parsed.
func (p *parser) parseAlterModifyColumnAction(database, table string) (*ast.SchemaChange, error) {
	ifColumnExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	savedPosition := p.Position
	columnName, err := p.parseColumnPath()
	if err != nil {
		return nil, err
	}
	if mutation, handled, actionErr := p.tryParseModifyColumnSubAction(database, table, columnName); handled {
		if mutation != nil {
			switch op := mutation.Op.(type) {
			case *ast.ModifyColumnProperty:
				op.IfColumnExists = ifColumnExists
			case *ast.AlterColumn:
				op.IfColumnExists = ifColumnExists
			}
		}
		return mutation, actionErr
	}
	if p.IsKeyword("DEFAULT") {
		return p.parseModifyColumnDefault(database, table, columnName, ifColumnExists)
	}
	p.Position = savedPosition
	column, err := p.parseClickHouseColumn()
	if err != nil {
		return nil, err
	}
	placement, err := p.parsePlacement()
	if err != nil {
		return nil, err
	}
	altered := &ast.AlterColumn{
		AlterTableTarget: ast.AlterTable(database, table),
		Column:           column.Name,
		Action:           &ast.ReplaceColumn{Definition: column, RefusesNullKey: false},
		Placement: ast.Placement{
			Kind:   placement.Kind,
			Anchor: placement.Anchor,
		},
		IfColumnExists: false,
	}
	mutation := ast.NewSchemaChange(altered)
	altered.IfColumnExists = ifColumnExists
	return mutation, nil
}

// parseModifyColumnDefault handles `MODIFY COLUMN name DEFAULT expr`, which gives the
// column a default and keeps its type.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
// Takes columnName (string) which is the name of the column being modified.
// Takes ifColumnExists (bool) which is true when the clause said IF EXISTS.
//
// Returns *ast.SchemaChange which sets the column's default.
// Returns error when the placement after the expression is malformed.
func (p *parser) parseModifyColumnDefault(database, table, columnName string, ifColumnExists bool) (*ast.SchemaChange, error) {
	var modifiers sqlmodel.Column
	for p.applyColumnModifier(&modifiers) {
	}
	placement, err := p.parsePlacement()
	if err != nil {
		return nil, err
	}
	altered := &ast.AlterColumn{
		AlterTableTarget: ast.AlterTable(database, table),
		Column:           columnName,
		Action:           ast.SetDefault(true),
		Placement: ast.Placement{
			Kind:   placement.Kind,
			Anchor: placement.Anchor,
		},
		IfColumnExists: false,
	}
	mutation := ast.NewSchemaChange(altered)
	altered.IfColumnExists = ifColumnExists
	return mutation, nil
}

// tryParseModifyColumnSubAction handles the REMOVE, MODIFY COMMENT, and RESET SETTING
// sub-target forms of MODIFY COLUMN.
//
// Once a sub-action keyword has been consumed the handled flag is true, so the caller
// must not fall through to column-type parsing. In that case a non-nil error means the
// sub-action was malformed. A malformed sub-action surfaces as an error rather than a
// silent no-op, otherwise the whole ALTER statement is dropped without explanation.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
// Takes columnName (string) which is the name of the column being modified.
//
// Returns *ast.SchemaChange which describes the sub-action, nil when none was matched.
// Returns bool which is true once a sub-action keyword has been consumed.
// Returns error when a consumed sub-action keyword is malformed.
func (p *parser) tryParseModifyColumnSubAction(database, table, columnName string) (*ast.SchemaChange, bool, error) {
	switch {
	case p.MatchKeyword("REMOVE"):
		property, parseErr := p.parseIdentifierOrKeyword()
		if parseErr != nil {
			return nil, true, parseErr
		}
		if strings.EqualFold(property, "DEFAULT") {
			return ast.NewSchemaChange(&ast.AlterColumn{
				AlterTableTarget: ast.AlterTable(database, table),
				Column:           columnName,
				Action:           ast.SetDefault(false),
				Placement:        ast.Placement{},
				IfColumnExists:   false,
			}), true, nil
		}
		return p.buildModifyColumnMutation(database, table, columnName,
			engineKeyColumnRemove, strings.ToUpper(property)), true, nil
	case p.MatchKeyword("MODIFY"):
		if !p.MatchKeyword("COMMENT") {
			return nil, true, dialectkit.NewParseError(p.Current(), "expected COMMENT after MODIFY COLUMN "+columnName+" MODIFY")
		}
		commentText := ""
		if p.Current().Kind == tokenString {
			commentText = p.Current().Value
			p.Advance()
		}
		return p.buildModifyColumnMutation(database, table, columnName,
			engineKeyColumnModifyCmt, commentText), true, nil
	case p.MatchKeyword("RESET"):
		if !p.MatchKeyword("SETTING") {
			return nil, true, dialectkit.NewParseError(p.Current(), "expected SETTING after MODIFY COLUMN "+columnName+" RESET")
		}
		settingName, settingErr := p.parseIdentifierOrKeyword()
		if settingErr != nil {
			return nil, true, settingErr
		}
		return p.buildModifyColumnMutation(database, table, columnName,
			engineKeyColumnResetSet, settingName), true, nil
	}
	return nil, false, nil
}

// buildModifyColumnMutation records a modification to a column property.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
// Takes columnName (string) which is the name of the column being modified.
// Takes key (string) which identifies the property clause.
// Takes value (string) which holds the operand of the clause.
//
// Returns *ast.SchemaChange which applies the column modification.
func (*parser) buildModifyColumnMutation(database, table, columnName, key, value string) *ast.SchemaChange {
	return ast.NewSchemaChange(&ast.ModifyColumnProperty{
		Table:          sqlmodel.TableName{Schema: database, Name: table},
		Column:         columnName,
		Clause:         key,
		Value:          value,
		ClusterClause:  ast.ClusterClause{},
		IfColumnExists: false,
	})
}

// parseAlterModifyQuery handles `ALTER TABLE v MODIFY QUERY <select>` for refreshable
// materialised views.
//
// Takes database (string) which is the schema name of the target view.
// Takes table (string) which is the name of the target view.
//
// Returns *ast.SchemaChange which describes the replacement query.
// Returns error which is always nil for this clause.
func (p *parser) parseAlterModifyQuery(database, table string) (*ast.SchemaChange, error) {
	newQuery := p.consumeRemainderAsText()
	return ast.NewSchemaChange(&ast.ModifyQuery{
		View:          sqlmodel.TableName{Schema: database, Name: table},
		Query:         newQuery,
		ClusterClause: ast.ClusterClause{},
	}), nil
}

// parseAlterModifyRefresh handles the refresh-policy sub-targets of `ALTER TABLE v
// MODIFY` for refreshable materialised views.
//
// Takes database (string) which is the schema name of the target view.
// Takes table (string) which is the name of the target view.
// Takes kind (string) which is the MODIFY sub-target keyword being handled.
//
// Returns *ast.SchemaChange which describes the refresh-policy change.
// Returns error which is always nil for this clause.
func (p *parser) parseAlterModifyRefresh(database, table, kind string) (*ast.SchemaChange, error) {
	refresh := &ast.ModifyRefresh{
		View:          sqlmodel.TableName{Schema: database, Name: table},
		Clause:        kind,
		ClusterClause: ast.ClusterClause{},
		Schedule:      "",
		Interval:      "",
		Offset:        "",
		After:         "",
		Security:      "",
		Definer:       "",
	}
	switch kind {
	case keywordRefresh:
		p.captureRefreshClauseInto(refresh)
	case "SQL_SECURITY":
		if security, parseErr := p.parseIdentifierOrKeyword(); parseErr == nil {
			refresh.Security = strings.ToUpper(security)
		}
	case keywordDefiner:
		if p.Current().Kind == tokenOperator && p.Current().Value == "=" {
			p.Advance()
		}
		if name, parseErr := p.parseIdentifierOrKeyword(); parseErr == nil {
			refresh.Definer = name
		}
	}
	return ast.NewSchemaChange(refresh), nil
}

// captureRefreshClauseInto reads the `EVERY <interval> [OFFSET ...]` or `AFTER
// <interval>` body following a MODIFY REFRESH keyword.
//
// Takes refresh (*ast.ModifyRefresh) which receives the schedule and its operands.
func (p *parser) captureRefreshClauseInto(refresh *ast.ModifyRefresh) {
	switch {
	case p.MatchKeyword(keywordEvery):
		refresh.Schedule = keywordEvery
		refresh.Interval = p.captureIntervalText()
		if p.MatchKeyword("OFFSET") {
			refresh.Offset = p.captureIntervalText()
		}
	case p.MatchKeyword(keywordAfter):
		refresh.Schedule = keywordAfter
		refresh.After = p.captureIntervalText()
	}
}

// parseAlterModifyStatistics handles `ALTER TABLE x MODIFY STATISTICS col1[, col2, ...]
// TYPE type1[, type2, ...]`.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the modified statistics.
// Returns error which is always nil for this clause.
func (p *parser) parseAlterModifyStatistics(database, table string) (*ast.SchemaChange, error) {
	columns, types := p.parseStatisticsColumnAndTypeLists()
	return ast.NewSchemaChange(&ast.ModifyStatistics{
		Table:         sqlmodel.TableName{Schema: database, Name: table},
		Columns:       columns,
		Types:         types,
		ClusterClause: ast.ClusterClause{},
	}), nil
}

// parseAlterMaterializeNamed reads the named target plus the optional `IN PARTITION expr`
// clause for MATERIALIZE COLUMN, INDEX, or PROJECTION.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
// Takes makeOperation (func(ast.MaterializePart) ast.SchemaOp) which builds the requested
// materialization action.
//
// Returns *ast.SchemaChange which describes the materialise action.
// Returns error when the target name cannot be parsed.
func (p *parser) parseAlterMaterializeNamed(database, table string, makeOperation func(ast.MaterializePart) ast.SchemaOp) (*ast.SchemaChange, error) {
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(makeOperation(ast.MaterializePart{
		Table:         sqlmodel.TableName{Schema: database, Name: table},
		Name:          name,
		Partition:     p.materializePartition(),
		ClusterClause: ast.ClusterClause{},
	})), nil
}

// materializePartition reads an optional IN PARTITION expression.
//
// Returns string which is empty when there is no IN PARTITION expression.
func (p *parser) materializePartition() string {
	if !p.MatchKeyword("IN") || !p.MatchKeyword(keywordPartition) {
		return ""
	}
	return p.consumeUntilTopLevelCommaAsText()
}

// parseAlterMaterializeStatistics emits a mutation for `MATERIALIZE STATISTICS col_list
// [IN PARTITION expr]`.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the materialise statistics action.
// Returns error which is always nil for this clause.
func (p *parser) parseAlterMaterializeStatistics(database, table string) (*ast.SchemaChange, error) {
	columns := p.parseCommaSeparatedIdentifierList()
	return ast.NewSchemaChange(&ast.MaterializeStatistics{
		Table:         sqlmodel.TableName{Schema: database, Name: table},
		Columns:       columns,
		Partition:     p.materializePartition(),
		ClusterClause: ast.ClusterClause{},
	}), nil
}

// parseAlterMaterializeTTL emits a runtime-only mutation for the `MATERIALIZE TTL [IN
// PARTITION expr]` form.
//
// Takes database (string) which is the schema name of the target table.
// Takes table (string) which is the name of the target table.
//
// Returns *ast.SchemaChange which describes the materialise TTL action.
// Returns error which is always nil for this clause.
func (p *parser) parseAlterMaterializeTTL(database, table string) (*ast.SchemaChange, error) {
	return ast.NewSchemaChange(&ast.MaterializeTTL{
		Table:         sqlmodel.TableName{Schema: database, Name: table},
		Partition:     p.materializePartition(),
		ClusterClause: ast.ClusterClause{},
	}), nil
}

// atPlacement reports whether the cursor is on a column placement that ends the action,
// FIRST or AFTER name, followed by the end of the statement or a comma.
//
// Returns bool which is true on such a placement.
func (p *parser) atPlacement() bool {
	ends := func(candidate token) bool {
		return candidate.Kind == tokenComma || candidate.Kind == tokenSemicolon || candidate.Kind == tokenEOF
	}
	switch {
	case p.IsKeyword("FIRST"):
		return ends(p.Peek())
	case p.IsKeyword(keywordAfter):
		return p.Peek().Kind == tokenIdentifier && ends(p.PeekAt(2))
	default:
		return false
	}
}

// parseCreateIndex handles `CREATE INDEX [IF NOT EXISTS] name ON [db.]table expr TYPE
// indextype [GRANULARITY n]`, which adds a data-skipping index as ALTER TABLE ... ADD
// INDEX does.
//
// Returns *ast.SchemaChange which describes the added skipping index.
// Returns error when a name, ON or the index's expression is missing.
func (p *parser) parseCreateIndex() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence("CREATE", keywordIndex); err != nil {
		return nil, err
	}
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	if _, err := p.ExpectKeyword("ON"); err != nil {
		return nil, err
	}
	database, table, err := p.parseDatabaseQualifiedName()
	if err != nil {
		return nil, err
	}
	return p.parseSkippingIndexBody(database, table, name, ifNotExists)
}

// parseDropIndex handles `DROP INDEX [IF EXISTS] name ON [db.]table`, which drops a
// data-skipping index as ALTER TABLE ... DROP INDEX does.
//
// Returns *ast.SchemaChange which describes the dropped skipping index.
// Returns error when a name or ON is missing.
func (p *parser) parseDropIndex() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence("DROP", keywordIndex); err != nil {
		return nil, err
	}
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	if _, err := p.ExpectKeyword("ON"); err != nil {
		return nil, err
	}
	database, table, err := p.parseDatabaseQualifiedName()
	if err != nil {
		return nil, err
	}
	p.matchOnCluster()
	return droppedSkippingIndex(database, table, name, ifExists), nil
}
