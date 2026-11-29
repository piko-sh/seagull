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
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// keywordColumn is the COLUMN keyword used in ALTER TABLE ... COLUMN.
	keywordColumn = "COLUMN"

	// keywordComment is the COMMENT keyword that gives a table, a view, a column or a
	// dictionary its comment.
	keywordComment = "COMMENT"

	// keywordCreate is the CREATE keyword used to introduce a wide range of object kinds
	// (DICTIONARY, FUNCTION, ...).
	keywordCreate = "CREATE"

	// keywordDictionary is the DICTIONARY keyword used in CREATE DICTIONARY / DROP
	// DICTIONARY.
	keywordDictionary = "DICTIONARY"

	// dependsOnSeparator is the joiner used to flatten the DEPENDS ON table list captured
	// under EngineSpecific[MV_REFRESH_DEPENDS_ON].
	dependsOnSeparator = ", "

	// mvBooleanTrue is the canonical truthy string written into the MV_REFRESH_* /
	// MATERIALIZED / POPULATE EngineSpecific keys.
	mvBooleanTrue = "true"

	// keywordPopulate marks the POPULATE modifier in a CREATE MATERIALIZED VIEW body.
	keywordPopulate = "POPULATE"

	// keywordAs is the AS keyword that introduces a view body.
	keywordAs = "AS"

	// keywordEmpty marks the EMPTY modifier in a refreshable materialised view declaration.
	keywordEmpty = "EMPTY"

	// keywordDrop is the DROP keyword used by partition operations originating from `DROP
	// PARTITION` / `DROP DETACHED PARTITION`.
	keywordDrop = "DROP"

	// engineKeyMaterializedTarget is the EngineSpecific key under which `CREATE MATERIALIZED
	// VIEW ... TO target` captures the qualified destination table name.
	engineKeyMaterializedTarget = "MATERIALIZED_TARGET"
)

// parseAlterTable handles every ClickHouse `ALTER TABLE [db.]table ...` variant.
//
// ALTER UPDATE and ALTER DELETE are asynchronous mutation forms. The parser dispatches on
// the action keyword after the table name and emits one mutation per action. Multi-action
// ALTER (separated by commas) emits the primary mutation plus AdditionalMutations
// entries.
//
// ClickHouse has no ALTER TABLE IF EXISTS, so IF after ALTER TABLE is a syntax error.
//
// Returns *ast.SchemaChange which is the primary ALTER mutation.
// Returns error when the statement says IF EXISTS, or the table name or any action cannot
// be parsed.
func (p *parser) parseAlterTable() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence("ALTER", "TABLE"); err != nil {
		return nil, err
	}
	if p.IsKeyword("IF") {
		return nil, dialectkit.NewParseError(p.Current(), "ClickHouse's ALTER TABLE takes no IF EXISTS")
	}

	database, name, nameError := p.parseDatabaseQualifiedName()
	if nameError != nil {
		return nil, nameError
	}

	cluster := p.matchOnCluster()

	primary, primaryErr := p.parseSingleAlterAction(database, name)
	if primaryErr != nil {
		return nil, primaryErr
	}

	for p.Current().Kind == tokenComma {
		p.Advance()
		additional, additionalErr := p.parseSingleAlterAction(database, name)
		if additionalErr != nil {
			return nil, additionalErr
		}
		if additional == nil {
			continue
		}
		if primary == nil {
			primary = additional
			continue
		}
		primary.AdditionalMutations = append(primary.AdditionalMutations, additional)
	}

	if cluster != "" && primary != nil {
		if clustered, ok := primary.Op.(interface{ SetCluster(string) }); ok {
			clustered.SetCluster(cluster)
		}
	}

	return primary, nil
}

// parseSingleAlterAction reads one ALTER TABLE action and returns the corresponding
// SchemaChange.
//
// Recognised actions cover ADD COLUMN with optional DEFAULT and AFTER, DROP COLUMN,
// MODIFY COLUMN, RENAME COLUMN ... TO, MATERIALIZE COLUMN, MODIFY TTL, REMOVE TTL, REMOVE
// SAMPLE BY, MODIFY ORDER BY, MODIFY SETTING, UPDATE ... WHERE, and DELETE WHERE. Unknown
// actions return a non-nil error so the caller can surface a diagnostic. The cursor is
// left at the offending token.
//
// Takes database (string) which is the schema name parsed from the table name.
// Takes table (string) which is the table name the action applies to.
//
// Returns *ast.SchemaChange which is the parsed action mutation.
// Returns error when the action keyword is unrecognised or its body is malformed.
func (p *parser) parseSingleAlterAction(database, table string) (*ast.SchemaChange, error) {
	switch {
	case p.MatchKeyword("ADD"):
		return p.parseAlterAddAction(database, table)
	case p.MatchKeyword(keywordDrop):
		return p.parseAlterDropAction(database, table)
	case p.MatchKeyword("MODIFY"):
		return p.parseAlterModifyAction(database, table)
	case p.MatchKeyword("RENAME"):
		return p.parseAlterRenameAction(database, table)
	case p.MatchKeyword("MATERIALIZE"):
		return p.parseAlterMaterializeAction(database, table)
	case p.MatchKeyword("UPDATE"):
		return p.parseAlterUpdateAction(database, table)
	case p.MatchKeyword("DELETE"):
		return p.parseAlterDeleteAction(database, table)
	case p.MatchKeyword("CLEAR"):

		p.consumeUntilTopLevelComma()
		return nil, nil
	case p.MatchKeyword("REMOVE"):
		return nil, p.parseAlterRemoveAction()
	case p.MatchKeyword(keywordComment):
		return p.parseAlterCommentColumn(database, table)
	case p.MatchKeyword("FREEZE"):
		return p.parseAlterPartitionOperation(database, table, "FREEZE", false)
	case p.MatchKeyword("UNFREEZE"):
		return p.parseAlterPartitionOperation(database, table, "UNFREEZE", false)
	case p.MatchKeyword("ATTACH"):
		return p.parseAlterPartitionOperation(database, table, keywordAttach, false)
	case p.MatchKeyword("DETACH"):
		return p.parseAlterPartitionOperation(database, table, "DETACH", false)
	case p.MatchKeyword("MOVE"):
		return p.parseAlterPartitionOperation(database, table, "MOVE", false)
	case p.MatchKeyword("REPLACE"):
		return p.parseAlterPartitionOperation(database, table, "REPLACE", false)
	case p.MatchKeyword("FETCH"):
		return p.parseAlterPartitionOperation(database, table, "FETCH", false)
	default:
		return nil, dialectkit.NewParseError(p.Current(), "unexpected ALTER TABLE action")
	}
}

// parseAlterRemoveAction reads `REMOVE TTL` or `REMOVE SAMPLE BY`, which change nothing
// the catalogue holds.
//
// Returns error when REMOVE is followed by neither.
func (p *parser) parseAlterRemoveAction() error {
	if p.MatchKeyword("TTL") {
		return nil
	}
	if p.IsKeyword("SAMPLE") && p.Peek().IsKeyword(tokenIdentifier, kwBy) {
		p.Advance()
		p.Advance()
		return nil
	}
	return dialectkit.NewParseError(p.Current(), "expected TTL or SAMPLE BY after REMOVE")
}

// parseAlterAddAction handles `ALTER TABLE x ADD COLUMN ...` and the less-common sibling
// forms (ADD INDEX / ADD CONSTRAINT / ADD PROJECTION / ADD STATISTICS). Each sibling form
// is captured into its own mutation kind with its name and declaration metadata.
//
// Takes database (string) which is the schema name the column is added to.
// Takes table (string) which is the table name the column is added to.
//
// Returns *ast.SchemaChange which is the ADD action mutation.
// Returns error when the column definition or sibling form is malformed.
func (p *parser) parseAlterAddAction(database, table string) (*ast.SchemaChange, error) {
	switch {
	case p.MatchKeyword(keywordProjection):
		return p.parseAlterAddProjection(database, table)
	case p.MatchKeyword(keywordIndex):
		return p.parseAlterAddIndex(database, table)
	case p.MatchKeyword(keywordConstraint):
		return p.parseAlterAddConstraint(database, table)
	case p.MatchKeyword(keywordStatistics):
		return p.parseAlterAddStatistics(database, table)
	}
	p.MatchKeyword(keywordColumn)
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	columns, err := p.parseTableColumns()
	if err != nil {
		return nil, err
	}

	placement, placementErr := p.parsePlacement()
	if placementErr != nil {
		return nil, placementErr
	}

	return ast.NewSchemaChange(&ast.AddColumn{
		AlterTableTarget: ast.AlterTable(database, table),
		Columns:          columns,
		IfNotExists:      ifNotExists,
		Placement: ast.Placement{
			Kind:   placement.Kind,
			Anchor: placement.Anchor,
		},
		KeyNames:       nil,
		AttributeNames: nil,
		ReadingClauses: nil,
	}), nil
}

// parseAlterDropAction handles `ALTER TABLE x DROP COLUMN <name>` and its sibling forms
// (DROP INDEX / DROP CONSTRAINT / DROP PROJECTION / DROP STATISTICS / DROP PARTITION /
// DROP DETACHED PARTITION).
//
// Takes database (string) which is the schema name the drop applies to.
// Takes table (string) which is the table name the drop applies to.
//
// Returns *ast.SchemaChange which is the DROP action mutation.
// Returns error when the column name or sibling form is malformed.
func (p *parser) parseAlterDropAction(database, table string) (*ast.SchemaChange, error) {
	switch {
	case p.MatchKeyword(keywordProjection):
		return p.parseAlterDropProjection(database, table)
	case p.MatchKeyword(keywordIndex):
		return p.parseAlterDropIndex(database, table)
	case p.MatchKeyword(keywordConstraint):
		return p.parseAlterDropConstraint(database, table)
	case p.MatchKeyword(keywordStatistics):
		return p.parseAlterDropStatistics(database, table)
	case p.MatchKeyword(keywordPartition):
		return p.parseAlterPartitionOperation(database, table, keywordDrop, false)
	case p.MatchKeyword(keywordDetached):
		return p.parseAlterDropDetached(database, table)
	}
	p.MatchKeyword(keywordColumn)
	ifColumnExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	columnName, err := p.parseColumnPath()
	if err != nil {
		return nil, err
	}
	mutation := ast.NewSchemaChange(&ast.DropColumn{
		AlterTableTarget: ast.AlterTable(database, table),
		Name:             columnName,
		NestedPrefix:     columnName + nestedFieldSeparator,
		IfColumnExists:   ifColumnExists,
		Indexes:          ast.ColumnIndexesUnchanged,
		Cascade:          false,
	})
	return mutation, nil
}

// parseAlterModifyAction handles `MODIFY COLUMN ...` (type change) plus `MODIFY TTL`,
// `MODIFY ORDER BY`, `MODIFY SETTING`, `MODIFY QUERY` (for materialised views), `MODIFY
// REFRESH / DEFINER / SQL SECURITY` (refreshable materialised views), `MODIFY
// STATISTICS`, and other sub-targets.
//
// Takes database (string) which is the schema name the modify applies to.
// Takes table (string) which is the table name the modify applies to.
//
// Returns *ast.SchemaChange which is the MODIFY action mutation.
// Returns error when the MODIFY target is unrecognised or its body is malformed.
func (p *parser) parseAlterModifyAction(database, table string) (*ast.SchemaChange, error) {
	switch {
	case p.MatchKeyword(keywordColumn):
		return p.parseAlterModifyColumnAction(database, table)
	case p.MatchKeyword("QUERY"):
		return p.parseAlterModifyQuery(database, table)
	case p.MatchKeyword(keywordRefresh):
		return p.parseAlterModifyRefresh(database, table, keywordRefresh)
	case p.MatchKeyword(keywordSQL):
		if !p.MatchKeyword("SECURITY") {
			return nil, dialectkit.NewParseError(p.Current(), "expected SECURITY after MODIFY SQL")
		}
		return p.parseAlterModifyRefresh(database, table, "SQL_SECURITY")
	case p.MatchKeyword(keywordDefiner):
		return p.parseAlterModifyRefresh(database, table, keywordDefiner)
	case p.MatchKeyword(keywordStatistics):
		return p.parseAlterModifyStatistics(database, table)
	case p.MatchKeyword(keywordComment):
		return p.parseAlterModifyComment(database, table)
	case p.IsKeyword("TTL", "ORDER", "SETTING", "SAMPLE", "REMOVE", "RESET"):
		p.consumeUntilTopLevelComma()
		return nil, nil
	default:
		return nil, dialectkit.NewParseError(p.Current(), "unexpected MODIFY target")
	}
}

// parseAlterCommentColumn handles `COMMENT COLUMN [IF EXISTS] <name> 'text'`, which gives
// a column of the table or view its comment.
//
// Takes database (string) which is the schema name the comment applies to.
// Takes table (string) which is the table name the comment applies to.
//
// Returns *ast.SchemaChange which sets the column's comment.
// Returns error when COLUMN, the column's name or the comment is missing.
func (p *parser) parseAlterCommentColumn(database, table string) (*ast.SchemaChange, error) {
	if !p.MatchKeyword(keywordColumn) {
		return nil, dialectkit.NewParseError(p.Current(), "expected COLUMN after COMMENT")
	}
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	columnName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	comment, err := p.parseCommentString("expected the comment of column " + columnName + " as a string")
	if err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.Comment{
		Object:              sqlmodel.TableName{Schema: database, Name: table},
		Column:              columnName,
		Text:                comment,
		IfColumnExists:      ifExists,
		ClusterClause:       ast.ClusterClause{},
		On:                  ast.ObjectKindAny,
		RequireObject:       false,
		ArrayType:           false,
		SchemaQualifiedType: false,
		BuiltinType:         nil,
	}), nil
}

// parseAlterModifyComment handles `MODIFY COMMENT 'text'`, which gives the table or view
// its comment.
//
// Takes database (string) which is the schema name the comment applies to.
// Takes table (string) which is the table name the comment applies to.
//
// Returns *ast.SchemaChange which sets the comment.
// Returns error when the comment is missing.
func (p *parser) parseAlterModifyComment(database, table string) (*ast.SchemaChange, error) {
	comment, err := p.parseCommentString("expected the comment as a string after MODIFY COMMENT")
	if err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.Comment{
		Object:              sqlmodel.TableName{Schema: database, Name: table},
		Text:                comment,
		ClusterClause:       ast.ClusterClause{},
		Column:              "",
		On:                  ast.ObjectKindAny,
		RequireObject:       false,
		ArrayType:           false,
		SchemaQualifiedType: false,
		BuiltinType:         nil,
		IfColumnExists:      false,
	}), nil
}

// parseCommentString consumes the string a comment clause gives.
//
// Takes message (string) which says what is missing when no string follows.
//
// Returns string which is the comment.
// Returns error when the current token is not a string.
func (p *parser) parseCommentString(message string) (string, error) {
	if p.Current().Kind != tokenString {
		return "", dialectkit.NewParseError(p.Current(), message)
	}
	comment := p.Current().Value
	p.Advance()
	return comment, nil
}

// parseAlterRenameAction handles `RENAME COLUMN <old> TO <new>`.
//
// Takes database (string) which is the schema name the rename applies to.
// Takes table (string) which is the table name the rename applies to.
//
// Returns *ast.SchemaChange which is the RENAME COLUMN mutation.
// Returns error when COLUMN, the names, or TO are missing or malformed.
func (p *parser) parseAlterRenameAction(database, table string) (*ast.SchemaChange, error) {
	if !p.MatchKeyword(keywordColumn) {
		return nil, dialectkit.NewParseError(p.Current(), "expected COLUMN after RENAME")
	}
	ifColumnExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	oldName, err := p.parseColumnPath()
	if err != nil {
		return nil, err
	}
	if !p.MatchKeyword("TO") {
		return nil, dialectkit.NewParseError(p.Current(), "expected TO after RENAME COLUMN")
	}
	newName, err := p.parseColumnPath()
	if err != nil {
		return nil, err
	}
	mutation := ast.NewSchemaChange(&ast.RenameColumn{
		AlterTableTarget: ast.AlterTable(database, table),
		From:             oldName,
		To:               newName,
		IfColumnExists:   ifColumnExists,
	})
	return mutation, nil
}

// parseAlterMaterializeAction handles the MATERIALIZE family of ALTER actions and emits a
// dedicated mutation per sub-target.
//
// The recognised sub-targets are MATERIALIZE COLUMN, MATERIALIZE INDEX, MATERIALIZE
// PROJECTION, MATERIALIZE TTL, and MATERIALIZE STATISTICS, each accepting an optional IN
// PARTITION expression.
//
// Takes database (string) which is the schema name the action applies to.
// Takes table (string) which is the table name the action applies to.
//
// Returns *ast.SchemaChange which is the MATERIALIZE mutation.
// Returns error when the sub-target is unrecognised or its body is malformed.
func (p *parser) parseAlterMaterializeAction(database, table string) (*ast.SchemaChange, error) {
	switch {
	case p.MatchKeyword(keywordProjection):
		return p.parseAlterMaterializeNamed(database, table,
			func(part ast.MaterializePart) ast.SchemaOp { return &ast.MaterializeProjection{MaterializePart: part} })
	case p.MatchKeyword(keywordIndex):
		return p.parseAlterMaterializeNamed(database, table,
			func(part ast.MaterializePart) ast.SchemaOp { return &ast.MaterializeIndex{MaterializePart: part} })
	case p.MatchKeyword(keywordStatistics):
		return p.parseAlterMaterializeStatistics(database, table)
	case p.MatchKeyword(keywordColumn):
		return p.parseAlterMaterializeNamed(database, table,
			func(part ast.MaterializePart) ast.SchemaOp { return &ast.MaterializeColumn{MaterializePart: part} })
	case p.MatchKeyword("TTL"):
		return p.parseAlterMaterializeTTL(database, table)
	default:
		return nil, dialectkit.NewParseError(p.Current(), "expected COLUMN / INDEX / PROJECTION / TTL / STATISTICS after MATERIALIZE")
	}
}

// parseAlterUpdateAction handles `ALTER TABLE x UPDATE col = expr [, ...] WHERE
// predicate`, ClickHouse's asynchronous mutation form.
//
// The catalogue records a MutationAsyncDataUpdate with the SET / WHERE clause body
// reconstructed into EngineSpecific. The mutation does not change the table's schema
// view, so type resolution and column lookups against the table remain stable across the
// migration.
//
// Takes database (string) which is the schema name the update applies to.
// Takes table (string) which is the table name the update applies to.
//
// Returns *ast.SchemaChange which is the async update mutation.
// Returns error when the update body cannot be captured.
func (p *parser) parseAlterUpdateAction(database, table string) (*ast.SchemaChange, error) {
	body := p.consumeUntilTopLevelCommaAsText()
	return ast.NewSchemaChange(&ast.AsyncDataUpdate{
		Target:        sqlmodel.TableName{Schema: database, Name: table},
		Body:          body,
		ClusterClause: ast.ClusterClause{},
	}), nil
}

// parseAlterDeleteAction records the predicate of an asynchronous ALTER TABLE DELETE.
//
// Takes database (string) which is the schema name the delete applies to.
// Takes table (string) which is the table name the delete applies to.
//
// Returns *ast.SchemaChange which is the async delete mutation.
// Returns error when the delete body cannot be captured.
func (p *parser) parseAlterDeleteAction(database, table string) (*ast.SchemaChange, error) {
	body := p.consumeUntilTopLevelCommaAsText()
	return ast.NewSchemaChange(&ast.AsyncDataDelete{
		Target:        sqlmodel.TableName{Schema: database, Name: table},
		Body:          body,
		ClusterClause: ast.ClusterClause{},
	}), nil
}

// parseCreateView parses the view declaration and its SELECT for later column type
// resolution.
//
// Returns *ast.SchemaChange which is the CREATE VIEW mutation.
// Returns error when the view name or body cannot be parsed.
func (p *parser) parseCreateView() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCreate); err != nil {
		return nil, err
	}
	replaces := p.skipCreatePrefixesInParser()
	if _, err := p.ExpectKeyword("VIEW"); err != nil {
		return nil, err
	}
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	database, name, err := p.parseDatabaseQualifiedName()
	if err != nil {
		return nil, err
	}
	view := ast.NewCreateView(sqlmodel.TableName{Schema: database, Name: name})
	view.IfNotExists = ifNotExists
	view.Replaces = replaces
	mutation := ast.NewSchemaChange(view)
	if cluster := p.matchOnCluster(); cluster != "" {
		view.EngineSpecific = map[string]string{engineClauseOnCluster: cluster}
	}

	declaredColumns := p.tryParseViewColumnList()
	p.MatchKeyword("AS")
	view.Definition = p.analyseViewBody(declaredColumns, ast.UndeclaredColumnsRefused)
	if view.Definition != nil {
		view.Columns = dialectkit.ColumnsFromNames(declaredColumns)
	}
	view.UndeclaredColumns = ast.UndeclaredColumnsRefused
	p.readStoredComment(&view.RelationStorage)
	return mutation, nil
}

// tryParseViewColumnList consumes an optional parenthesised column list following a view
// name (`CREATE VIEW v (a, b, c) AS SELECT ...`).
//
// Returns []string which are the declared column names, or nil when the next token is not
// a `(`.
func (p *parser) tryParseViewColumnList() []string {
	if p.Current().Kind != tokenLeftParen {
		return nil
	}
	p.Advance()
	var names []string
	for !p.AtEnd() {
		if p.Current().Kind != tokenIdentifier {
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
	if p.Current().Kind == tokenRightParen {
		p.Advance()
	}
	return names
}

// analyseViewBody runs analyseSelect over the query body through a child parser and moves
// past it.
//
// The body runs to the end of the statement, less a COMMENT 'text' that may end it, which
// is left for parseViewComment. The result is nil when the body is empty or does not
// start with a SELECT or WITH keyword, and the caller then keeps the view without a typed
// definition. A body that does start so but does not parse, words left after its query
// among them, fails the statement.
//
// Takes declaredColumns ([]string) which are the explicit view column names that override
// the analyser's output names when present.
// Takes undeclared (ast.UndeclaredColumns) which says whether a declared list shorter
// than the query is taken. A plain view's list renames the query's columns by position,
// and the engine refuses one of another length. A materialised view's list is the target
// table's schema, which it matches by name. ClickHouse refuses a plain view's list beside
// a star in its query, whatever its length.
//
// Returns *ast.RawQueryAnalysis which is the analysed SELECT body, or nil when the body
// is empty, not a SELECT, or does not parse.
func (p *parser) analyseViewBody(declaredColumns []string, undeclared ast.UndeclaredColumns) *ast.RawQueryAnalysis {
	body := trimViewComment(p.Tokens[p.Position:p.statementEnd()])
	p.Position += len(body)
	if len(body) == 0 {
		return nil
	}

	viewParser := p.newChildParser(body)
	if !viewParser.IsKeyword("SELECT") && !viewParser.IsKeyword("WITH") {
		return nil
	}
	viewAnalysis, analyseError := viewParser.analyseSelect()
	if analyseError != nil || viewAnalysis == nil {
		p.recordSyntaxError(analyseError)
		return nil
	}

	if undeclared == ast.UndeclaredColumnsRefused && len(declaredColumns) > 0 && slices.ContainsFunc(viewAnalysis.OutputColumns, dialectkit.IsStarColumn) {
		p.recordSyntaxError(dialectkit.NewParseError(p.Current(), "ClickHouse refuses a column list on a view whose query holds a star; list the query's columns"))
		return nil
	}
	if len(declaredColumns) > 0 {
		if overlayErr := dialectkit.OverlayViewColumnNames(viewAnalysis, declaredColumns, undeclared); overlayErr != nil {
			p.recordSyntaxError(dialectkit.NewParseError(p.Current(), overlayErr.Error()))
			return nil
		}
	}
	return viewAnalysis
}

// trimViewComment drops the COMMENT 'text' that may end a view's statement from the
// tokens after AS, leaving its query.
//
// Takes tokens ([]token) which run from the query to the end of the statement.
//
// Returns []token which is the query.
func trimViewComment(tokens []token) []token {
	count := len(tokens)
	if count >= 2 && tokens[count-1].Kind == tokenString && tokens[count-2].IsKeyword(tokenIdentifier, keywordComment) {
		return tokens[:count-2]
	}
	return tokens
}

// parseViewComment reads the optional COMMENT 'text' after the view query.
//
// Returns string which contains the comment text.
// Returns bool which reports whether a comment was present.
func (p *parser) parseViewComment() (string, bool) {
	if !p.IsKeyword(keywordComment) || p.Peek().Kind != tokenString {
		return "", false
	}
	p.Advance()
	comment := p.Current().Value
	p.Advance()
	return comment, true
}

// readStoredComment records the comment in the storage clauses when one was written.
//
// Takes storage (*ast.RelationStorage) which receives the parsed comment.
func (p *parser) readStoredComment(storage *ast.RelationStorage) {
	if comment, ok := p.parseViewComment(); ok {
		if storage.EngineSpecific == nil {
			storage.EngineSpecific = map[string]string{}
		}
		storage.EngineSpecific[engineClauseComment] = comment
		storage.Comment = comment
	}
}

// parseCreateMaterializedView handles the full `CREATE MATERIALIZED VIEW` grammar.
//
// It accepts the optional IF NOT EXISTS guard, a column list, the refresh clauses
// (REFRESH, RANDOMIZE FOR, DEPENDS ON, APPEND or EMPTY), a storage target (TO
// target_table or an inline ENGINE / PARTITION BY / ORDER BY declaration), the trailing
// modifiers (POPULATE, DEFINER, SQL SECURITY, COMMENT), and the AS SELECT body.
// Refreshable materialised view clauses are captured into EngineSpecific under MV_* keys.
//
// Returns *ast.SchemaChange which is the CREATE VIEW mutation.
// Returns error when any clause or the SELECT body cannot be parsed.
func (p *parser) parseCreateMaterializedView() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCreate); err != nil {
		return nil, err
	}
	p.skipCreatePrefixesInParser()
	if err := p.expectKeywordSequence("MATERIALIZED", "VIEW"); err != nil {
		return nil, err
	}
	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	database, name, err := p.parseDatabaseQualifiedName()
	if err != nil {
		return nil, err
	}
	view := ast.NewCreateView(sqlmodel.TableName{Schema: database, Name: name})
	view.IfNotExists = ifNotExists
	view.EngineSpecific = map[string]string{
		"MATERIALIZED": mvBooleanTrue,
	}
	mutation := ast.NewSchemaChange(view)
	if cluster := p.matchOnCluster(); cluster != "" {
		view.EngineSpecific[engineClauseOnCluster] = cluster
	}
	typedColumns, typedErr := p.tryParseTypedViewColumns()
	if typedErr != nil {
		return nil, typedErr
	}
	declaredColumns := p.tryParseViewColumnList()
	p.parseMaterializedViewRefreshClauses(view)
	if storageErr := p.parseMaterializedViewStorageClauses(view); storageErr != nil {
		return nil, storageErr
	}
	if typedColumns == nil {
		if typedColumns, typedErr = p.tryParseTypedViewColumns(); typedErr != nil {
			return nil, typedErr
		}
	}
	if modifierErr := p.parseMaterializedViewTrailingModifiers(view); modifierErr != nil {
		return nil, modifierErr
	}
	p.parseMaterializedViewBody(view, declaredColumns)
	if typedColumns != nil {
		view.Columns = typedColumns
		view.Definition = nil
	}
	return mutation, nil
}

// tryParseTypedViewColumns reads a materialized view's typed column list.
//
// The view query fills these columns by name. A list without types is left for the
// name-only parser.
//
// Returns []sqlmodel.Column which holds the declared columns, or nil when no typed list
// follows.
// Returns error when a column definition is malformed or the list is not closed.
func (p *parser) tryParseTypedViewColumns() ([]sqlmodel.Column, error) {
	if p.Current().Kind != tokenLeftParen || p.Peek().Kind != tokenIdentifier {
		return nil, nil
	}
	if follower := p.PeekAt(2).Kind; follower == tokenComma || follower == tokenRightParen {
		return nil, nil
	}
	p.Advance()
	var columns []sqlmodel.Column
	for {
		column, err := p.parseClickHouseColumn()
		if err != nil {
			return nil, err
		}
		columns = append(columns, column)
		if p.Current().Kind == tokenComma {
			p.Advance()
			continue
		}
		if p.Current().Kind != tokenRightParen {
			return nil, dialectkit.NewParseError(p.Current(), "expected ',' or ')' in the materialised view's column list")
		}
		p.Advance()
		return columns, nil
	}
}

// parseMaterializedViewStorageClauses recognises the optional `TO target` clause or the
// inline storage declaration (ENGINE / PARTITION / ORDER / etc.) following the refresh
// clauses.
//
// Takes mutation (*ast.CreateView) which receives the captured storage metadata in its
// EngineSpecific map.
//
// Returns error when the TO target or an inline engine clause is malformed.
func (p *parser) parseMaterializedViewStorageClauses(mutation *ast.CreateView) error {
	if p.MatchKeyword(keywordTo) {
		_, target, targetErr := p.parseDatabaseQualifiedName()
		if targetErr != nil {
			return targetErr
		}
		mutation.EngineSpecific[engineKeyMaterializedTarget] = target
		return nil
	}
	if p.IsKeyword(keywordPopulate, keywordEmpty, keywordAs, keywordDefiner, keywordSQL, engineClauseComment) {
		return nil
	}
	return p.parseTableEngineClauses(&mutation.RelationStorage)
}

// parseMaterializedViewTrailingModifiers recognises the POPULATE / EMPTY / DEFINER / SQL
// SECURITY / COMMENT modifiers placed between the storage clause and the AS SELECT body.
//
// Takes mutation (*ast.CreateView) which receives the captured modifier metadata in its
// EngineSpecific map.
//
// Returns error when a recognised security clause has a malformed body.
func (p *parser) parseMaterializedViewTrailingModifiers(mutation *ast.CreateView) error {
	if p.MatchKeyword(keywordPopulate) {
		mutation.EngineSpecific[keywordPopulate] = mvBooleanTrue
	}
	if p.MatchKeyword(keywordEmpty) {
		mutation.EngineSpecific["MV_REFRESH_EMPTY"] = mvBooleanTrue
	}
	if securityErr := p.parseMaterializedViewSecurityClauses(mutation); securityErr != nil {
		return securityErr
	}
	if p.MatchKeyword(keywordComment) && p.Current().Kind == tokenString {
		mutation.EngineSpecific[engineClauseComment] = p.Current().Value
		p.Advance()
	}
	return nil
}

// parseMaterializedViewBody analyses the optional `AS SELECT ...` body. The declared
// column list (when present) overrides the analyser's output column names so the
// materialised view's projection matches the explicit declaration.
//
// Takes view (*ast.CreateView) which receives the analysed view definition and columns.
// Takes declaredColumns ([]string) which override the analyser's output names.
func (p *parser) parseMaterializedViewBody(view *ast.CreateView, declaredColumns []string) {
	if !p.MatchKeyword(keywordAs) {
		return
	}
	view.Definition = p.analyseViewBody(declaredColumns, ast.UndeclaredColumnsKept)
	if view.Definition != nil {
		view.Columns = dialectkit.ColumnsFromNames(declaredColumns)
	}
	view.UndeclaredColumns = ast.UndeclaredColumnsUnchecked
	p.readStoredComment(&view.RelationStorage)
}

// parseMaterializedViewRefreshClauses recognises the refreshable MV REFRESH / RANDOMIZE
// FOR / DEPENDS ON / APPEND clauses.
//
// Takes mutation (*ast.CreateView) which receives the captured refresh metadata in its
// EngineSpecific map.
func (p *parser) parseMaterializedViewRefreshClauses(mutation *ast.CreateView) {
	for {
		switch {
		case p.MatchKeyword(keywordRefresh):
			p.captureRefreshClause(mutation)
		case p.MatchKeyword("RANDOMIZE"):
			if p.MatchKeyword("FOR") {
				mutation.EngineSpecific["MV_REFRESH_RANDOMIZE"] = p.captureIntervalText()
			}
		case p.MatchKeyword("DEPENDS"):
			if p.MatchKeyword("ON") {
				mutation.EngineSpecific["MV_REFRESH_DEPENDS_ON"] = p.captureDependsOnList()
			}
		case p.MatchKeyword("APPEND"):
			mutation.EngineSpecific["MV_REFRESH_APPEND"] = mvBooleanTrue
		default:
			return
		}
	}
}

// captureRefreshClause reads the body of a REFRESH clause.
//
// Takes mutation (*ast.CreateView) which receives the captured refresh kind and interval
// in its EngineSpecific map.
func (p *parser) captureRefreshClause(mutation *ast.CreateView) {
	switch {
	case p.MatchKeyword(keywordEvery):
		mutation.EngineSpecific[engineKeyMVRefreshKind] = keywordEvery
		mutation.EngineSpecific[engineKeyMVRefreshInterval] = p.captureIntervalText()
		if p.MatchKeyword("OFFSET") {
			mutation.EngineSpecific[engineKeyMVRefreshOffset] = p.captureIntervalText()
		}
	case p.MatchKeyword(keywordAfter):
		mutation.EngineSpecific[engineKeyMVRefreshKind] = keywordAfter
		mutation.EngineSpecific[engineKeyMVRefreshAfter] = p.captureIntervalText()
	}
}

// captureIntervalText reads an interval-shaped expression up to a recognised tail keyword
// or top-level boundary.
//
// The terminating set is the recognised MV boundary keyword family plus a top-level
// comma. Statement splitting strips the terminators before parsing so the helper does not
// need to guard against them inside a single statement's token stream.
//
// Returns string which is the trimmed interval expression text.
func (p *parser) captureIntervalText() string {
	var builder strings.Builder
	for !p.AtEnd() {
		current := p.Current()
		if current.Kind == tokenIdentifier && isMaterializedViewBoundaryKeyword(current) {
			break
		}
		if current.Kind == tokenComma {
			break
		}
		writeTokenAsSourceText(&builder, current)
		builder.WriteByte(' ')
		p.Advance()
	}
	return strings.TrimSpace(builder.String())
}

// captureDependsOnList reads the comma-separated table identifier list following `DEPENDS
// ON`.
//
// Returns string which is the table list flattened with the dependsOnSeparator.
func (p *parser) captureDependsOnList() string {
	var entries []string
	for !p.AtEnd() {
		_, name, parseErr := p.parseDatabaseQualifiedName()
		if parseErr != nil {
			return strings.Join(entries, dependsOnSeparator)
		}
		entries = append(entries, name)
		if p.Current().Kind == tokenComma {
			p.Advance()
			continue
		}
		break
	}
	return strings.Join(entries, dependsOnSeparator)
}

// parseDropDictionary handles `DROP DICTIONARY [IF EXISTS] [db.]name`.
//
// Returns *ast.SchemaChange which is the DROP DICTIONARY mutation.
// Returns error when the dictionary name cannot be parsed.
func (p *parser) parseDropDictionary() (*ast.SchemaChange, error) {
	if err := p.expectKeywordSequence(keywordDrop, keywordDictionary); err != nil {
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
	return ast.NewSchemaChange(&ast.DropDictionary{
		Dictionary: sqlmodel.TableName{Schema: database, Name: name},
		Cluster:    p.matchOnCluster(),
		DropGuard:  ast.DropGuard{IfExists: ifExists},
	}), nil
}

// parseRenameTable handles `RENAME TABLE old TO new [, ...]` (and the DICTIONARY /
// DATABASE variants). Multiple renames in a single statement produce a primary mutation
// plus AdditionalMutations.
//
// Returns *ast.SchemaChange which is the primary rename mutation.
// Returns error when the RENAME keyword or any clause cannot be parsed.
func (p *parser) parseRenameTable() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("RENAME"); err != nil {
		return nil, err
	}

	if _, err := p.ExpectKeyword("TABLE", "DICTIONARY", "DATABASE"); err != nil {
		return nil, err
	}

	primary, err := p.parseSingleRename()
	if err != nil {
		return nil, err
	}
	for p.Current().Kind == tokenComma {
		p.Advance()
		additional, additionalErr := p.parseSingleRename()
		if additionalErr != nil {
			return nil, additionalErr
		}
		primary.AdditionalMutations = append(primary.AdditionalMutations, additional)
		primary.AdditionalMutations = append(primary.AdditionalMutations, additional.AdditionalMutations...)
		additional.AdditionalMutations = nil
	}
	return primary, nil
}

// parseSingleRename reads one `old [TO|AS] new` rename clause. Optional trailing `ON
// CLUSTER c` sets the cluster on the rename.
//
// Returns *ast.SchemaChange which is the rename mutation.
// Returns error when the names or the TO keyword are missing.
func (p *parser) parseSingleRename() (*ast.SchemaChange, error) {
	oldDB, oldName, err := p.parseDatabaseQualifiedName()
	if err != nil {
		return nil, err
	}
	if !p.MatchKeyword("TO") {
		return nil, dialectkit.NewParseError(p.Current(), "expected TO")
	}
	newDB, newName, newErr := p.parseDatabaseQualifiedName()
	if newErr != nil {
		return nil, newErr
	}
	renameRelation := &ast.RenameRelation{
		AlteredRelation: ast.AlteredRelation{
			AlterTableTarget: ast.AlterTable(oldDB, oldName),
			TargetKind:       ast.ObjectKindAny,
		},
		NewName: newName,

		IndexScope: ast.IndexNamesInSchema,
	}
	mutation := ast.NewSchemaChange(renameRelation)
	if newDB != "" && newDB != oldDB {
		mutation.AdditionalMutations = []*ast.SchemaChange{ast.NewSchemaChange(&ast.MoveRelation{
			AlteredRelation: ast.AlteredRelation{
				AlterTableTarget: ast.AlterTable(oldDB, newName),
				TargetKind:       ast.ObjectKindAny,
			},
			NewSchema: newDB,
		})}
	}
	if cluster := p.matchOnCluster(); cluster != "" {
		renameRelation.Cluster = cluster
	}
	return mutation, nil
}

// parseExchangeTables handles `EXCHANGE TABLES a AND b [ON CLUSTER c]`, ClickHouse's
// atomic two-table swap. The mutation names the left table by SchemaName and TableName
// and the right by CounterpartSchema and NewName.
//
// Both halves of the swap may carry a database qualifier. The optional ON CLUSTER clause
// is captured under engineClauseOnCluster matching the convention used by
// parseSingleRename.
//
// Returns *ast.SchemaChange which is the EXCHANGE TABLES mutation.
// Returns error when TABLES, AND, or either table name is missing.
func (p *parser) parseExchangeTables() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("EXCHANGE"); err != nil {
		return nil, err
	}
	if !p.MatchKeyword("TABLES") {
		return nil, dialectkit.NewParseError(p.Current(), "expected TABLES after EXCHANGE")
	}
	leftDB, leftName, leftErr := p.parseDatabaseQualifiedName()
	if leftErr != nil {
		return nil, leftErr
	}
	if !p.MatchKeyword("AND") {
		return nil, dialectkit.NewParseError(p.Current(), "expected AND between exchange targets")
	}
	rightDB, rightName, rightErr := p.parseDatabaseQualifiedName()
	if rightErr != nil {
		return nil, rightErr
	}
	return ast.NewSchemaChange(&ast.ExchangeTables{
		Left:    sqlmodel.TableName{Schema: leftDB, Name: leftName},
		Right:   sqlmodel.TableName{Schema: rightDB, Name: rightName},
		Cluster: p.matchOnCluster(),
	}), nil
}

// parseTruncateTable handles `TRUNCATE TABLE [IF EXISTS] [db.]name` and leaves the
// catalogue unchanged.
//
// Returns *ast.SchemaChange which is always nil for this operation.
// Returns error which is always nil because the statement is consumed wholesale.
func (p *parser) parseTruncateTable() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("TRUNCATE"); err != nil {
		return nil, err
	}
	p.MatchKeyword("TABLE")
	if _, err := p.MatchIfExists(); err != nil {
		return nil, err
	}
	p.consumeRemainder()
	return nil, nil
}

// parseOptimize handles the ClickHouse table-optimisation DDL (`... TABLE [db.]name
// [FINAL] [DEDUPLICATE] [BY col_list]`).
//
// This is a pure runtime operation with no catalogue effect.
//
// Returns *ast.SchemaChange which is always nil for this operation.
// Returns error which is always nil because the statement is consumed wholesale.
func (p *parser) parseOptimize() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("OPTIMIZE"); err != nil {
		return nil, err
	}
	p.consumeRemainder()
	return nil, nil
}

// parseSystem handles `SYSTEM FLUSH | RELOAD | START | STOP ...`. Pure runtime operation.
//
// Returns *ast.SchemaChange which is always nil for this operation.
// Returns error which is always nil because the statement is consumed wholesale.
func (p *parser) parseSystem() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("SYSTEM"); err != nil {
		return nil, err
	}
	p.consumeRemainder()
	return nil, nil
}

// parseUseDatabase handles `USE name` and leaves the catalogue unchanged.
//
// Returns *ast.SchemaChange which is always nil for this operation.
// Returns error when the database name is absent.
func (p *parser) parseUseDatabase() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("USE"); err != nil {
		return nil, err
	}
	_, err := p.parseIdentifierOrKeyword()
	return nil, err
}

// parseShow handles SHOW TABLES / SHOW DATABASES / SHOW CREATE TABLE / etc. The catalogue
// stays unchanged.
//
// Returns *ast.SchemaChange which is always nil for this operation.
// Returns error which is always nil because the statement is consumed wholesale.
func (p *parser) parseShow() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("SHOW"); err != nil {
		return nil, err
	}
	p.consumeRemainder()
	return nil, nil
}

// parseSet handles `SET name = value` and leaves the catalogue unchanged.
//
// Returns *ast.SchemaChange which is always nil for this operation.
// Returns error which is always nil because the statement is consumed wholesale.
func (p *parser) parseSet() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("SET"); err != nil {
		return nil, err
	}
	p.consumeRemainder()
	return nil, nil
}

// isMaterializedViewBoundaryKeyword reports whether the identifier terminates an interval
// or DEPENDS-ON expression.
//
// Takes candidate (token) which is the token to test, and a delimited identifier never
// matches.
//
// Returns bool which is true when the identifier ends the expression.
func isMaterializedViewBoundaryKeyword(candidate token) bool {
	switch candidate.Keyword(tokenIdentifier) {
	case "OFFSET", "RANDOMIZE", "DEPENDS", "APPEND", keywordTo, engineClauseEngine,
		"POPULATE", "EMPTY", keywordDefiner, keywordSQL, engineClauseComment, "AS",
		"PARTITION", "ORDER", "PRIMARY", "SAMPLE", engineClauseTTL, "SETTINGS":
		return true
	default:
		return false
	}
}

// emitCaptureToken writes one token's serialised form into builder (used by
// captureParenthesisedBodyAsText). Returns the updated paren depth plus finished=true
// when the matching close paren has been reached, so the caller can return the
// accumulated text.
//
// Takes builder (*strings.Builder), the destination buffer.
// Takes candidate (token), the token to emit.
// Takes depth (int), the current paren depth before this token.
//
// Returns newDepth (int), the depth after accounting for this token.
// Returns finished (bool), true when this token closed the outer parens.
func emitCaptureToken(builder *strings.Builder, candidate token, depth int) (newDepth int, finished bool) {
	switch candidate.Kind {
	case tokenLeftParen:
		builder.WriteByte('(')
		return depth + 1, false
	case tokenRightParen:
		depth--
		if depth == 0 {
			return depth, true
		}
		builder.WriteByte(')')
		return depth, false
	case tokenComma:
		builder.WriteString(", ")
	case tokenString:
		emitSpacingIfNeeded(builder)
		builder.WriteByte('\'')
		builder.WriteString(escapeClickHouseStringBody(candidate.Value))
		builder.WriteByte('\'')
	case tokenIdentifier, tokenNumber, tokenOperator:
		emitSpacingIfNeeded(builder)
		builder.WriteString(candidate.Value)
	case tokenDot:
		builder.WriteByte('.')
	default:
	}
	return depth, false
}

// escapeClickHouseStringBody re-escapes a decoded string-literal body so it can be safely
// re-wrapped in single quotes.
//
// The tokeniser stores the unescaped body (it collapses a doubled single quote and a
// backslash-escaped single quote to one single quote, and a doubled backslash to one
// backslash), so a faithful re-emit must escape the backslash first (otherwise the
// backslashes added for quotes would themselves be doubled) and then double the single
// quotes. This is the same convention the generated ClickHouse value formatter uses for
// composite literals.
//
// Takes body (string) which is the decoded string-literal contents.
//
// Returns string which is the re-escaped body without the enclosing quotes.
func escapeClickHouseStringBody(body string) string {
	escaped := strings.ReplaceAll(body, "\\", "\\\\")
	return strings.ReplaceAll(escaped, "'", "''")
}

// emitSpacingIfNeeded writes a separator space when the last emitted byte requires one
// before the next identifier-like token. Centralised so emitCaptureToken's call-sites do
// not duplicate the lastByteNeedsSpace guard.
//
// Takes builder (*strings.Builder) which is the destination buffer to space.
func emitSpacingIfNeeded(builder *strings.Builder) {
	if builder.Len() > 0 && lastByteNeedsSpace(builder.String()) {
		builder.WriteByte(' ')
	}
}

// lastByteNeedsSpace reports whether the previously emitted byte requires a separating
// space before the next identifier-like token. Used by captureParenthesisedBodyAsText to
// avoid concatenating two identifiers together when their tokens were adjacent in the
// source.
//
// Takes emitted (string) which is the text accumulated so far.
//
// Returns bool which is true when a separating space is required.
func lastByteNeedsSpace(emitted string) bool {
	if emitted == "" {
		return false
	}
	last := emitted[len(emitted)-1]
	switch last {
	case '(', ' ', '.':
		return false
	default:
		return true
	}
}
