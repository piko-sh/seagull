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
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// parseCreateOrDropTrigger dispatches to the create or drop trigger parser.
//
// Takes kind (statementKind) which selects the create or drop branch.
//
// Returns *ast.SchemaChange which describes the trigger mutation.
// Returns error when the chosen parser fails.
func (p *parser) parseCreateOrDropTrigger(kind statementKind) (*ast.SchemaChange, error) {
	if kind == statementKindCreateTrigger {
		return p.parseCreateTrigger()
	}
	return p.parseDropTrigger()
}

// parseCreateTrigger parses a CREATE [OR REPLACE] [CONSTRAINT] TRIGGER statement, which
// holds its timing and events, the table it is ON, the clauses that may follow the table,
// and the EXECUTE FUNCTION or EXECUTE PROCEDURE call that every trigger ends with.
//
// Returns *ast.SchemaChange which describes the trigger mutation.
// Returns error when a part of the statement is missing or malformed.
func (p *parser) parseCreateTrigger() (*ast.SchemaChange, error) {
	if err := p.requireKeyword(keywordCREATE); err != nil {
		return nil, err
	}
	p.skipOrReplace()
	p.MatchKeyword(keywordCONSTRAINT)
	if err := p.requireKeyword("TRIGGER"); err != nil {
		return nil, err
	}

	triggerName, err := p.requireIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	if err := p.parseTriggerEvents(); err != nil {
		return nil, err
	}
	if err := p.requireKeyword(keywordON); err != nil {
		return nil, err
	}
	tableSchema, tableName, err := p.requireRelationName()
	if err != nil {
		return nil, err
	}
	if err := p.parseTriggerClauses(); err != nil {
		return nil, err
	}
	if err := p.parseTriggerCall(); err != nil {
		return nil, err
	}

	return ast.NewSchemaChange(&ast.CreateTrigger{
		Trigger: sqlmodel.TableName{Name: triggerName, Schema: ""},
		Table:   sqlmodel.TableName{Schema: tableSchema, Name: tableName},
	}), nil
}

// parseTriggerEvents consumes a trigger's timing, BEFORE, AFTER or INSTEAD OF, and the
// events it fires on, INSERT, UPDATE [OF column, ...], DELETE or TRUNCATE, joined by OR.
//
// Returns error when the timing or an event is missing.
func (p *parser) parseTriggerEvents() error {
	if p.MatchKeyword("INSTEAD") {
		if err := p.requireKeyword("OF"); err != nil {
			return err
		}
	} else if err := p.requireKeyword("BEFORE", "AFTER"); err != nil {
		return err
	}
	for {
		if err := p.requireKeyword("INSERT", "UPDATE", "DELETE", "TRUNCATE"); err != nil {
			return err
		}
		if p.Tokens[p.Position-1].IsKeyword(tokenIdentifier, "UPDATE") && p.MatchKeyword("OF") {
			if err := p.parseTriggerColumns(); err != nil {
				return err
			}
		}
		if !p.MatchKeyword("OR") {
			return nil
		}
	}
}

// parseTriggerColumns consumes the column names of an UPDATE OF event.
//
// Returns error when a name is missing.
func (p *parser) parseTriggerColumns() error {
	for {
		if _, err := p.requireIdentifierOrKeyword(); err != nil {
			return err
		}
		if p.Current().Kind != tokenComma {
			return nil
		}
		p.Advance()
	}
}

// parseTriggerClauses consumes the clauses a trigger may carry between its table and its
// call, such as FROM table, NOT DEFERRABLE, DEFERRABLE, INITIALLY IMMEDIATE or DEFERRED,
// REFERENCING {OLD | NEW} TABLE [AS] name, FOR [EACH] {ROW | STATEMENT} and WHEN
// (condition).
//
// Returns error when a clause is malformed.
func (p *parser) parseTriggerClauses() error {
	for {
		consumed, err := p.parseTriggerClause()
		if err != nil || !consumed {
			return err
		}
	}
}

// parseTriggerClause consumes one of the clauses parseTriggerClauses reads.
//
// Returns bool which is true when a clause was consumed.
// Returns error when the clause is malformed.
func (p *parser) parseTriggerClause() (bool, error) {
	switch {
	case p.MatchKeyword("FROM"):
		_, _, err := p.requireRelationName()
		return true, err
	case p.IsKeyword(keywordNOT) && p.Peek().IsKeyword(tokenIdentifier, "DEFERRABLE"):
		p.Advance()
		p.Advance()
		return true, nil
	case p.MatchKeyword("DEFERRABLE"):
		return true, nil
	case p.MatchKeyword("INITIALLY"):
		return true, p.requireKeyword("IMMEDIATE", "DEFERRED")
	case p.MatchKeyword("REFERENCING"):
		return true, p.parseTriggerTransitionTables()
	case p.MatchKeyword("FOR"):
		p.MatchKeyword("EACH")
		return true, p.requireKeyword("ROW", "STATEMENT")
	case p.IsKeyword("WHEN") && p.Peek().Kind == tokenLeftParen:
		p.Advance()
		return true, p.requireSkipParenthesised()
	default:
		return false, nil
	}
}

// parseTriggerTransitionTables consumes the {OLD | NEW} TABLE [AS] name entries of a
// REFERENCING clause.
//
// Returns error when an entry is malformed.
func (p *parser) parseTriggerTransitionTables() error {
	if err := p.requireKeyword("OLD", "NEW"); err != nil {
		return err
	}
	for {
		if err := p.requireKeyword(keywordTABLE); err != nil {
			return err
		}
		p.MatchKeyword(keywordAS)
		if _, err := p.requireIdentifierOrKeyword(); err != nil {
			return err
		}
		if !p.MatchKeyword("OLD") && !p.MatchKeyword("NEW") {
			return nil
		}
	}
}

// parseTriggerCall consumes the EXECUTE {FUNCTION | PROCEDURE} name (arguments) call that
// ends a trigger.
//
// Returns error when the call is missing or its argument list is unbalanced.
func (p *parser) parseTriggerCall() error {
	if err := p.requireKeyword("EXECUTE"); err != nil {
		return err
	}
	if err := p.requireKeyword("FUNCTION", "PROCEDURE"); err != nil {
		return err
	}
	if _, _, err := p.requireSchemaQualifiedName(); err != nil {
		return err
	}
	if p.Current().Kind != tokenLeftParen {
		return p.syntaxError("expected '(' to open the trigger function's arguments")
	}
	return p.requireSkipParenthesised()
}

// parseDropTrigger parses a DROP TRIGGER statement.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the trigger name fails to parse.
func (p *parser) parseDropTrigger() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordDROP, "TRIGGER"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	triggerName, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}

	var table sqlmodel.TableName
	if p.MatchKeyword(keywordON) {
		schema, name, nameError := p.requireRelationName()
		if nameError != nil {
			return nil, nameError
		}
		table = sqlmodel.TableName{Schema: schema, Name: name}
	}
	p.MatchKeyword(keywordCASCADE)
	p.MatchKeyword(keywordRESTRICT)

	return ast.NewSchemaChange(&ast.DropTrigger{
		Trigger:   sqlmodel.TableName{Name: triggerName, Schema: ""},
		Table:     table,
		DropGuard: ast.DropGuard{IfExists: ifExists},
	}), nil
}

// parseCreateSequence parses a CREATE SEQUENCE statement. The sequence carries the
// columns a query reading it as a relation sees.
//
// Returns *ast.SchemaChange which describes the sequence mutation.
// Returns error when the sequence name or options fail to parse.
func (p *parser) parseCreateSequence() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordCREATE, "SEQUENCE"); err != nil {
		return nil, err
	}

	ifNotExists, err := p.MatchIfNotExists()
	if err != nil {
		return nil, err
	}

	schema, sequenceName, err := p.parseRelationName()
	if err != nil {
		return nil, err
	}

	ownedByTable, ownedByColumn, ownedError := p.parseSequenceOptions(false)
	if ownedError != nil {
		return nil, ownedError
	}

	return ast.NewSchemaChange(&ast.CreateSequence{
		Sequence:    sqlmodel.TableName{Schema: schema, Name: sequenceName},
		IfNotExists: ifNotExists,
		Owner:       sqlmodel.ColumnOrigin{Table: sqlmodel.TableName{Schema: "", Name: ownedByTable}, Column: ownedByColumn},
		Columns:     slices.Clone(sequenceRelationColumns),
		Replaces:    false,
	}), nil
}

// parseSequenceOptions parses the options of a CREATE or ALTER SEQUENCE, as
// parseSequenceOption reads each, until one is not an option.
//
// Takes altering (bool) which is true for ALTER SEQUENCE, which also takes RESTART, OWNER
// TO and SET LOGGED or UNLOGGED.
//
// Returns ownedTable (string) which is the OWNED BY table when present.
// Returns ownedColumn (string) which is the OWNED BY column when present.
// Returns err (error) when an option is malformed.
func (p *parser) parseSequenceOptions(altering bool) (ownedTable string, ownedColumn string, err error) {
	for {
		if p.IsKeyword("OWNED") {
			table, column, ownedError := p.parseSequenceOwnedBy()
			if ownedError != nil {
				return "", "", ownedError
			}
			ownedTable, ownedColumn = table, column
			continue
		}
		consumed, optionError := p.parseSequenceOption(altering)
		if optionError != nil {
			return "", "", optionError
		}
		if !consumed {
			return ownedTable, ownedColumn, nil
		}
	}
}

// parseSequenceOwnedBy parses an OWNED BY {table[.column] | NONE} sequence option.
//
// Returns tableName (string) which is the owning table, or empty for NONE.
// Returns columnName (string) which is the owning column, or empty when not written.
// Returns err (error) when BY is missing or the target fails to parse.
func (p *parser) parseSequenceOwnedBy() (tableName string, columnName string, err error) {
	p.Advance()
	if err := p.requireKeyword(keywordBY); err != nil {
		return "", "", err
	}
	if p.MatchKeyword("NONE") {
		return "", "", nil
	}
	tableName, columnName, err = p.parseOwnedByTarget()
	if err != nil {
		return "", "", p.recordSyntaxError(err)
	}
	return tableName, columnName, nil
}

// parseSequenceOption consumes one sequence option other than OWNED BY.
//
// Takes altering (bool) which is true for ALTER SEQUENCE.
//
// Returns bool which is true when an option was consumed.
// Returns error when an option misses its value.
func (p *parser) parseSequenceOption(altering bool) (bool, error) {
	switch {
	case p.MatchKeyword(keywordAS):
		_, err := p.requireIdentifierOrKeyword()
		return true, err
	case p.MatchKeyword("INCREMENT"):
		p.MatchKeyword(keywordBY)
		return true, p.requireSequenceNumber()
	case p.MatchKeyword("MINVALUE"), p.MatchKeyword("MAXVALUE"), p.MatchKeyword("CACHE"):
		return true, p.requireSequenceNumber()
	case p.MatchKeyword("START"):
		p.MatchKeyword(keywordWITH)
		return true, p.requireSequenceNumber()
	case p.MatchKeyword("CYCLE"):
		return true, nil
	case p.IsKeyword("NO") && (p.Peek().IsKeyword(tokenIdentifier, "MINVALUE") ||
		p.Peek().IsKeyword(tokenIdentifier, "MAXVALUE") || p.Peek().IsKeyword(tokenIdentifier, "CYCLE")):
		p.Advance()
		p.Advance()
		return true, nil
	default:
		return p.parseFlavourSequenceOption(altering)
	}
}

// parseFlavourSequenceOption consumes one of the sequence options only some flavours or
// only ALTER SEQUENCE take. These are VIRTUAL and PER {NODE | SESSION} CACHE n where the
// flavour allows them, and RESTART [[WITH] n], OWNER TO name and SET {LOGGED | UNLOGGED}
// when altering.
//
// Takes altering (bool) which is true for ALTER SEQUENCE.
//
// Returns bool which is true when an option was consumed.
// Returns error when an option misses its value.
func (p *parser) parseFlavourSequenceOption(altering bool) (bool, error) {
	switch {
	case p.CockroachDBClauses && p.MatchKeyword("VIRTUAL"):
		return true, nil
	case p.CockroachDBClauses && p.MatchKeyword("PER"):
		if err := p.requireKeyword("NODE", "SESSION"); err != nil {
			return true, err
		}
		if err := p.requireKeyword("CACHE"); err != nil {
			return true, err
		}
		return true, p.requireSequenceNumber()
	case altering && p.MatchKeyword("RESTART"):
		if p.MatchKeyword(keywordWITH) {
			return true, p.requireSequenceNumber()
		}
		if p.isSequenceNumber() {
			return true, p.requireSequenceNumber()
		}
		return true, nil
	case altering && p.IsKeyword("OWNER") && p.Peek().IsKeyword(tokenIdentifier, keywordTO):
		p.Advance()
		p.Advance()
		_, err := p.requireIdentifierOrKeyword()
		return true, err
	case altering && p.IsKeyword(keywordSET) &&
		(p.Peek().IsKeyword(tokenIdentifier, "LOGGED") || p.Peek().IsKeyword(tokenIdentifier, "UNLOGGED")):
		p.Advance()
		p.Advance()
		return true, nil
	default:
		return false, nil
	}
}

// isSequenceNumber reports whether the cursor is on a number, signed or not.
//
// Returns bool which is true on a number or a sign before one.
func (p *parser) isSequenceNumber() bool {
	current := p.Current()
	if current.Kind == tokenOperator && (current.Raw == "-" || current.Raw == "+") {
		return p.Peek().Kind == tokenNumber
	}
	return current.Kind == tokenNumber
}

// requireSequenceNumber consumes the number a sequence option takes, signed or not.
//
// Returns error when there is no number.
func (p *parser) requireSequenceNumber() error {
	if !p.isSequenceNumber() {
		return p.syntaxError("expected a number")
	}
	if p.Current().Kind == tokenOperator {
		p.Advance()
	}
	p.Advance()
	return nil
}

// parseOwnedByTarget parses an OWNED BY target of table[.column].
//
// Returns tableName (string) which is the owning table name.
// Returns columnName (string) which is the owning column name when present.
// Returns err (error) when an identifier fails to parse.
func (p *parser) parseOwnedByTarget() (tableName string, columnName string, err error) {
	tableName, nameError := p.parseIdentifierOrKeyword()
	if nameError != nil {
		return "", "", nameError
	}
	if p.Current().Kind != tokenDot {
		return tableName, "", nil
	}
	p.Advance()
	columnName, columnError := p.parseIdentifierOrKeyword()
	if columnError != nil {
		return "", "", columnError
	}
	return tableName, columnName, nil
}

// parseAlterSequence parses an ALTER SEQUENCE statement. RENAME TO and SET SCHEMA move
// the sequence, as on a table, and its other options leave the catalogue alone.
//
// The mutation is restricted to a sequence, so the catalogue never renames or moves a
// table or view of the same name, as PostgreSQL refuses to.
//
// Returns *ast.SchemaChange which renames or moves the sequence, or nil when the
// statement changes only its options.
// Returns error when the sequence's name or the new name is missing.
func (p *parser) parseAlterSequence() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordALTER, "SEQUENCE"); err != nil {
		return nil, err
	}
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	schema, sequenceName, err := p.requireRelationName()
	if err != nil {
		return nil, err
	}
	kind := ast.MutationAlterTableRenameTable
	switch {
	case p.IsKeyword("RENAME") && p.Peek().IsKeyword(tokenIdentifier, keywordTO):
		p.Advance()
		p.Advance()
	case p.IsKeyword(keywordSET) && p.Peek().IsKeyword(tokenIdentifier, keywordSCHEMA):
		p.Advance()
		p.Advance()
		kind = ast.MutationAlterTableSetSchema
	default:
		_, _, err := p.parseSequenceOptions(true)
		return nil, err
	}
	newName, err := p.requireIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	target := ast.AlteredRelation{
		AlterTableTarget: ast.AlterTableTarget{
			Table:         sqlmodel.TableName{Schema: schema, Name: sequenceName},
			IfExists:      ifExists,
			Only:          false,
			ClusterClause: ast.ClusterClause{},
		},
		TargetKind: ast.ObjectKindSequence,
	}
	if kind == ast.MutationAlterTableSetSchema {
		return ast.NewSchemaChange(&ast.MoveRelation{AlteredRelation: target, NewSchema: newName}), nil
	}
	return ast.NewSchemaChange(&ast.RenameRelation{
		AlteredRelation: target,
		NewName:         newName,

		IndexScope: ast.IndexNamesInSchema,
	}), nil
}

// parseDropSequence parses a DROP SEQUENCE statement.
//
// Returns *ast.SchemaChange which describes the drop mutation.
// Returns error when the sequence name fails to parse.
func (p *parser) parseDropSequence() (*ast.SchemaChange, error) {
	if err := p.requireKeywordSequence(keywordDROP, "SEQUENCE"); err != nil {
		return nil, err
	}

	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}

	return p.parseDropTargets(func() (*ast.SchemaChange, error) {
		schema, sequenceName, nameError := p.parseRelationName()
		if nameError != nil {
			return nil, nameError
		}
		return ast.NewSchemaChange(&ast.DropSequence{
			Sequence:  sqlmodel.TableName{Schema: schema, Name: sequenceName},
			DropGuard: ast.DropGuard{IfExists: ifExists},
		}), nil
	}, false)
}
