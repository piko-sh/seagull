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

package catalogue

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/diagbuild"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/fault"
	"seagull.sh/seagull/internal/panicguard"
	"seagull.sh/seagull/internal/sqlmodel"
)

// applyStatements iterates over parsed DDL statements, interprets each one via the
// engine, and applies the resulting mutations to the catalogue.
//
// A panic in a dialect or builder is logged once with its stack and reported as Q070 on
// the statement's line. Replay continues with the next statement.
//
// Takes statements ([]ast.ParsedStatement) which holds the parsed DDL statements.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the source migration file.
// Takes readOnlyOverrides (map[int]*bool) which maps the offset of each statement that
// creates a function under a read-only directive to the directive's value.
// Takes source (migrationSource) which holds the migration's text and filename, for
// diagnostic locations.
//
// Returns []diag.SourceError which holds any diagnostics encountered during
// interpretation or application, a mutation the catalogue refuses reported on the line of
// the statement that made it. It stops early, with what it found so far, when the context
// is cancelled.
func (b *catalogueBuilder) applyStatements(
	ctx context.Context,
	statements []ast.ParsedStatement,
	origin sqlmodel.MigrationOrigin,
	readOnlyOverrides map[int]*bool,
	source migrationSource,
) []diag.SourceError {
	var diagnostics []diag.SourceError
	for position, statement := range statements {
		if ctx.Err() != nil {
			return diagnostics
		}
		b.statement = statementSite{filename: source.filename, line: source.lineOf(statement.Location)}
		origin.Statement = position

		var applied []diag.SourceError
		readOnly := readOnlyOverrides[statement.Location]
		err := panicguard.Run(ctx, "catalogue: apply migration statement", func() error {
			b.applyStatement(ctx, statement, origin, readOnly, source, &applied)
			return nil
		})
		diagnostics = append(diagnostics, applied...)
		diagnostics = append(diagnostics, b.statementDiagnostics...)
		b.statementDiagnostics = nil
		if err != nil {
			diagnostics = append(diagnostics, b.statementFailure(source, "failed to apply statement", err))
		}
	}
	return diagnostics
}

// VisibleDDLType searches only schemas with a known position, preserving the dialect
// fallback when a runtime path could select a different owner.
//
// Takes schema (string) which is the type's schema qualifier, or empty.
// Takes name (string) which is the type's name.
// Takes implicitSchema (string) which is searched first for an unqualified name, or
// empty.
//
// Returns sqlmodel.SQLType which is the type found, or the zero value.
// Returns bool which is true when a type was found on a known part of the path.
func (b *catalogueBuilder) VisibleDDLType(schema, name, implicitSchema string) (sqlmodel.SQLType, bool) {
	if b.searchPaths.unresolved {
		return sqlmodel.SQLType{}, false
	}
	path := b.catalogue.SchemaNamesFor(schema)
	if schema == "" {
		first := b.searchPaths.unknownPosition()
		if first == opaqueSearchPath {
			return sqlmodel.SQLType{}, false
		}
		implicitFirst := implicitSchema != "" && !slices.Contains(path, implicitSchema)
		if first > 0 {
			path = path[:min(len(path), first-1)]
		}
		if implicitFirst {
			path = append([]string{implicitSchema}, path...)
		}
	}
	for _, owner := range path {
		candidate := sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, name)
		candidate.Schema = owner
		if found := b.catalogue.ResolveNamedType(candidate); found.Category != sqlmodel.TypeCategoryUnknown {
			return found, true
		}
	}
	return sqlmodel.SQLType{}, false
}

// applyStatement interprets one statement via the engine and applies its mutations, the
// primary first and then each additional one.
//
// Takes statement (ast.ParsedStatement) which is the statement.
// Takes origin (sqlmodel.MigrationOrigin) which identifies the statement's migration and
// position.
// Takes readOnly (*bool) which is the value a read-only directive gives the functions the
// statement creates, or nil when no directive precedes it.
// Takes source (migrationSource) which holds the migration's text and filename.
// Takes applied (*[]diag.SourceError) which receives the statement's diagnostics in
// order, so those found before a panic are kept.
func (b *catalogueBuilder) applyStatement(
	ctx context.Context,
	statement ast.ParsedStatement,
	origin sqlmodel.MigrationOrigin,
	readOnly *bool,
	source migrationSource,
	applied *[]diag.SourceError,
) {
	mutation, ddlError := b.engine.ApplyDDL(ctx, b, statement)
	if ddlError != nil {
		if ctx.Err() == nil {
			*applied = append(*applied, b.statementFailure(source, "failed to interpret DDL", ddlError))
		}
		return
	}
	if mutation == nil {
		if b.info.DDL.CheckQualifiedTypeCommentKind {
			b.domainComments.observe(nil)
		}
		b.searchPaths.sessionUnknown, b.searchPaths.localUnknown = opaqueSearchPath, opaqueSearchPath
		return
	}

	changes := flattenMutations(mutation)
	if err := b.checkAlterStoredTypes(changes); err != nil {
		*applied = append(*applied, b.mutationFailure(source, err))
		return
	}
	var created *sqlmodel.Table
	for position, next := range changes {
		if ctx.Err() != nil {
			return
		}
		if !b.withoutOrigins {
			next.Origin = origin
		}
		applyMigrationReadOnlyOverride(next, readOnly)
		*applied = append(*applied, b.unanalysedParts(next, source)...)
		*applied = append(*applied, b.mutationNotes(next, source)...)

		if b.applyStatementMutation(ctx, position, next, source, applied, &created) {
			return
		}
	}
}

// applyStatementMutation applies a schema change and records its diagnostics.
//
// A failed mutation removes the table created by the statement. The external object guard
// rejects migration changes before IF NOT EXISTS is considered.
//
// Takes position (int) which is the mutation's place in the statement.
// Takes next (*ast.SchemaChange) which is the mutation.
// Takes source (migrationSource) which holds the migration's text and filename.
// Takes applied (*[]diag.SourceError) which receives the mutation's diagnostics.
// Takes created (**sqlmodel.Table) which holds the table the statement created so far.
//
// Returns bool which is true when the rest of the statement must be skipped.
func (b *catalogueBuilder) applyStatementMutation(
	ctx context.Context,
	position int,
	next *ast.SchemaChange,
	source migrationSource,
	applied *[]diag.SourceError,
	created **sqlmodel.Table,
) bool {
	if b.info.DDL.CheckQualifiedTypeCommentKind {
		b.domainComments.observe(next)
	}
	if adopted, ok := b.adoptLiveObject(next, source); ok {
		*applied = append(*applied, adopted...)
		return true
	}
	if !b.searchPaths.unresolved {
		if refusal := b.refuseExternalTarget(next); refusal != nil {
			*applied = append(*applied, b.mutationFailure(source, refusal))
			return true
		}
	}
	before := b.createdTable(position, next)
	if before != nil && next.CreatedTable().IfNotExists {
		return true
	}
	mutationError := b.applyMutation(ctx, next)
	if after := b.createdTable(position, next); mutationError == nil && after != before {
		*created = after
	}
	if mutationError != nil {
		b.forgetCreatedTable(*created)
		*applied = append(*applied, b.mutationFailure(source, mutationError))
	}
	*applied = append(*applied, b.statementDiagnostics...)
	b.statementDiagnostics = nil
	return mutationError != nil
}

// createdTable finds the existing target of a leading CREATE TABLE on dialects with
// atomic table creation.
//
// Takes position (int) which is the mutation's place in the statement.
// Takes mutation (*ast.SchemaChange) which is the mutation.
//
// Returns *sqlmodel.Table which is the table the name holds now, or nil.
func (b *catalogueBuilder) createdTable(position int, mutation *ast.SchemaChange) *sqlmodel.Table {
	table := mutation.CreatedTable()
	if position != 0 || table == nil || !b.info.DDL.CreateTableIsAtomic {
		return nil
	}
	schemaName := table.Table.Schema
	if schemaName == "" {
		schemaName = b.creationSchema()
	}
	schema := b.catalogue.Schemas[b.key(schemaName)]
	if schema == nil {
		return nil
	}
	return schema.Tables[b.key(table.Table.Name)]
}

// forgetCreatedTable drops a table its CREATE TABLE created before a later part of the
// statement, such as an inline index, failed, as the engine creates nothing then.
//
// Takes table (*sqlmodel.Table) which is the table the statement created, or nil.
func (b *catalogueBuilder) forgetCreatedTable(table *sqlmodel.Table) {
	if table == nil {
		return
	}
	schema := b.catalogue.Schemas[b.key(table.Schema)]
	if schema != nil && schema.Tables[b.key(table.Name)] == table {
		delete(schema.Tables, b.key(table.Name))
	}
}

// flattenMutations lists a mutation and its nested changes in depth-first application
// order, clearing the nested changes to prevent duplicate replay.
//
// Takes mutation (*ast.SchemaChange) which is the statement's mutation.
//
// Returns []*ast.SchemaChange which holds the mutations in order.
func flattenMutations(mutation *ast.SchemaChange) []*ast.SchemaChange {
	if mutation == nil {
		return nil
	}
	carried := mutation.AdditionalMutations
	mutation.AdditionalMutations = nil
	flattened := []*ast.SchemaChange{mutation}
	for _, next := range carried {
		flattened = append(flattened, flattenMutations(next)...)
	}
	return flattened
}

// mutationFailure keeps a dialect's source location when a refusal depends on catalogue
// lookup. Other mutation errors belong to the statement as a whole.
//
// Takes source (migrationSource) which holds the migration's text and filename.
// Takes err (error) which is the mutation's error.
//
// Returns diag.SourceError which is a warning for an uncertain type path and an error
// otherwise.
func (b *catalogueBuilder) mutationFailure(source migrationSource, err error) diag.SourceError {
	if errors.Is(err, errUncertainTypePath) {
		return diagbuild.Block(source.filename, max(b.statement.line, 1), diag.CodePartlyAnalysed, diag.SeverityWarning, err.Error())
	}
	if errors.Is(err, fault.ErrParse) {
		return b.statementFailure(source, "failed to interpret DDL", err)
	}
	return diagbuild.Block(source.filename, max(b.statement.line, 1), mutationErrorCode(err), diag.SeverityError, err.Error())
}

// statementFailure reports a dialect's error on the statement being applied, at the place
// in the migration the error locates, or on the statement's line when it locates none. A
// recovered panic is reported as Q070 and anything else as Q010.
//
// Takes source (migrationSource) which holds the migration's text and filename.
// Takes failed (string) which says what failed.
// Takes err (error) which is the error.
//
// Returns diag.SourceError which is the error diagnostic.
func (b *catalogueBuilder) statementFailure(source migrationSource, failed string, err error) diag.SourceError {
	failure := diagbuild.Failure(source.filename, source.text, 1, failed, err)
	if failure.EndLine == 0 {
		failure.Line = max(b.statement.line, 1)
	}
	return failure
}

// unanalysedParts reports Q069 for each part the dialect could not analyse, using the
// statement's line if the part has no source location.
//
// Takes mutation (*ast.SchemaChange) which lists the parts.
// Takes source (migrationSource) which holds the migration's text and filename.
//
// Returns []diag.SourceError which holds one warning per part.
func (b *catalogueBuilder) unanalysedParts(mutation *ast.SchemaChange, source migrationSource) []diag.SourceError {
	if len(mutation.UnanalysedParts) == 0 {
		return nil
	}
	diagnostics := make([]diag.SourceError, 0, len(mutation.UnanalysedParts))
	for _, part := range mutation.UnanalysedParts {
		diagnostics = append(diagnostics, b.locatedWarning(source, part.Span, diag.CodePartlyAnalysed, part.Message))
	}
	return diagnostics
}

// mutationNotes reports the notes a dialect attached to a mutation about how the engine
// runs the statement.
//
// Takes mutation (*ast.SchemaChange) which holds the notes.
// Takes source (migrationSource) which locates them.
//
// Returns []diag.SourceError which holds one warning per note.
func (b *catalogueBuilder) mutationNotes(mutation *ast.SchemaChange, source migrationSource) []diag.SourceError {
	if len(mutation.Notes) == 0 {
		return nil
	}
	diagnostics := make([]diag.SourceError, 0, len(mutation.Notes))
	for _, note := range mutation.Notes {
		diagnostics = append(diagnostics, b.locatedWarning(source, note.Span, diag.CodeEngineReading, note.Message))
	}
	return diagnostics
}

// locatedWarning builds a warning at the place in the migration a dialect located, or on
// the statement's line when the place is unknown or falls outside the text.
//
// Takes source (migrationSource) which holds the migration's text and filename.
// Takes location (ast.Span) which is the place the dialect gave.
// Takes code (string) which is the diagnostic's code.
// Takes message (string) which is the warning.
//
// Returns diag.SourceError which is the warning.
func (b *catalogueBuilder) locatedWarning(source migrationSource, location ast.Span, code, message string) diag.SourceError {
	span := diagbuild.TextSpan{Line: max(b.statement.line, 1), Column: 1, EndLine: 0, EndColumn: 0}
	if location.Known() && location.Start >= 0 && location.End <= len(source.text) {
		span = diagbuild.SpanOf(source.text, 1, location.Start, location.End)
	}
	return diagbuild.Located(source.filename, span, code, diag.SeverityWarning, message, "")
}

// applyMutation dispatches a catalogue mutation and updates affected partitions and
// dependent views. IF EXISTS mutations targeting a missing object or column leave the
// catalogue unchanged.
//
// Takes mutation (*ast.SchemaChange) which holds the mutation to apply.
//
// Returns error when the mutation handler fails or the kind is unknown.
func (b *catalogueBuilder) applyMutation(ctx context.Context, mutation *ast.SchemaChange) error {
	if b.searchPaths.unresolved && mutation.Kind() != ast.MutationResetSearchPath {
		return nil
	}
	if b.skipsMissingTarget(mutation) {
		return nil
	}
	err := b.dispatchMutation(ctx, mutation)
	if err == nil && createsRelation(mutation.Kind()) {
		b.restoreBrokenViews()
	}
	if mutation.Kind() == ast.MutationDropSchema && len(b.partitionParents) > 0 {
		b.dropOrphanedPartitions()
	}
	if err == nil && len(b.followingViews.byView) > 0 && changesRelationColumns(mutation.Kind()) {
		b.deriveViewsAfterRelationChange(ctx, mutation)
	}
	return err
}

// deriveViewsAfterRelationChange updates the views that follow the changed columns.
//
// Takes mutation (*ast.SchemaChange) which is the applied change to a relation.
func (b *catalogueBuilder) deriveViewsAfterRelationChange(ctx context.Context, mutation *ast.SchemaChange) {
	var target sqlmodel.TableName
	var newName string
	switch op := mutation.Op.(type) {
	case *ast.RenameRelation:
		target, newName = op.Table, op.NewName
	case *ast.MoveRelation:
		target, newName = op.Table, op.NewSchema
	case *ast.RenameColumn:
		target, newName = op.Table, op.To
	case *ast.CreateTable:
		target = op.Table
	case *ast.CreateView:
		target = op.View
	case *ast.DropTable:
		target = op.Relation
	case *ast.DropView:
		target = op.Relation
	case *ast.AlterColumn:
		target = op.Table
	case *ast.RelationMetadata:
		target = op.Relation
	case *ast.AddColumn:
		target = op.Table
	case *ast.DropColumn:
		target = op.Table
	}
	b.deriveFollowingViews(ctx, b.changedRelations(target, newName))
}

// dispatchMutation applies relation and column changes, then dispatches other operations.
//
// Takes mutation (*ast.SchemaChange) which contains the schema change to apply.
//
// Returns error which reports a rejected schema change.
func (b *catalogueBuilder) dispatchMutation(ctx context.Context, mutation *ast.SchemaChange) error {
	switch operation := mutation.Op.(type) {
	case *ast.CreateTable:
		return b.applyCreateTable(ctx, &tableCreation{CreateTable: operation, origin: mutation.Origin, unanalysed: len(mutation.UnanalysedParts) > 0})
	case *ast.CreateView:
		return b.applyCreateView(ctx, operation, mutation.Origin, len(mutation.UnanalysedParts) > 0)
	case *ast.DropTable:
		return b.applyDropTable(&operation.DroppedRelation)
	case *ast.DropView:
		return b.applyDropView(&operation.DroppedRelation)
	case *ast.RenameRelation:
		return b.applyAlterTableRenameTable(operation)
	case *ast.MoveRelation:
		return b.applyAlterTableSetSchema(operation)
	case *ast.ExchangeTables:
		return b.applyExchangeTables(operation)
	case *ast.AttachPartition:
		return b.applyAttachPartition(operation)
	case *ast.DetachPartition:
		return b.applyDetachPartition(operation)
	case *ast.AddColumn:
		return b.applyAlterTableAddColumn(operation, mutation.Origin)
	case *ast.AlterColumn:
		return b.applyAlterTableAlterColumn(operation)
	case *ast.RenameColumn:
		return b.applyAlterTableRenameColumn(operation)
	case *ast.DropColumn:
		return b.applyAlterTableDropColumn(operation)
	case *ast.RelationMetadata:
		return b.applyRelationMetadata(operation)
	}
	return b.dispatchConstraintOrType(ctx, mutation)
}

// dispatchConstraintOrType applies constraints, indexes and type definitions.
//
// Takes mutation (*ast.SchemaChange) which contains the schema change to apply.
//
// Returns error which reports a rejected schema change.
func (b *catalogueBuilder) dispatchConstraintOrType(ctx context.Context, mutation *ast.SchemaChange) error {
	switch operation := mutation.Op.(type) {
	case *ast.AddConstraint:
		return b.applyAlterTableAddConstraint(operation, mutation.Origin)
	case *ast.DropConstraint:
		return b.applyAlterTableDropConstraint(operation)
	case *ast.RenameConstraint:
		return b.applyAlterTableRenameConstraint(operation)
	case *ast.CreateIndex:
		return b.applyCreateIndex(operation, mutation.Origin)
	case *ast.DropIndex:
		return b.applyDropIndex(operation)
	case *ast.AddProjection:
		return b.addTablePart(&operation.AddedTablePart, partProjection, func(parts *tableParts) *[]string { return &parts.projections })
	case *ast.DropProjection:
		return b.dropTablePart(&operation.DroppedTablePart, partProjection, func(parts *tableParts) *[]string { return &parts.projections })
	case *ast.AddSkippingIndex:
		return b.addTablePart(&operation.AddedTablePart, partIndex, func(parts *tableParts) *[]string { return &parts.skippingIndexes })
	case *ast.DropSkippingIndex:
		return b.dropTablePart(&operation.DroppedTablePart, partIndex, func(parts *tableParts) *[]string { return &parts.skippingIndexes })
	case *ast.CreateRange:
		return b.applyCreateRange(operation, mutation.Origin)
	case *ast.CreateEnum:
		return b.applyCreateEnum(operation, mutation.Origin)
	case *ast.AlterEnumAddValue:
		return b.applyAlterEnumAddValue(operation)
	case *ast.AlterEnumRenameValue:
		return b.applyAlterEnumRenameValue(operation)
	case *ast.DropEnum:
		return b.applyDropEnum(operation)
	case *ast.CreateCompositeType:
		return b.applyCreateCompositeType(operation, mutation.Origin)
	case *ast.CreateDomain:
		return b.applyCreateDomain(operation, mutation.Origin)
	case *ast.DropType:
		return b.applyDropType(operation)
	case *ast.AlterTypeRename:
		return b.applyAlterTypeRename(operation)
	case *ast.AlterTypeSetSchema:
		return b.applyAlterTypeSetSchema(operation)
	}
	return b.dispatchSchemaObject(ctx, mutation)
}

// dispatchSchemaObject applies named objects and changes to the search path.
//
// Takes mutation (*ast.SchemaChange) which contains the schema change to apply.
//
// Returns error which reports a rejected schema change.
func (b *catalogueBuilder) dispatchSchemaObject(ctx context.Context, mutation *ast.SchemaChange) error {
	switch operation := mutation.Op.(type) {
	case *ast.CreateFunction:
		return b.applyCreateFunction(ctx, operation, mutation.Origin)
	case *ast.DropFunction:
		return b.applyDropFunction(operation)
	case *ast.CreateSchema:
		return b.applyCreateSchema(operation)
	case *ast.DropSchema:
		return b.applyDropSchema(operation)
	case *ast.CreateSequence:
		return b.applyCreateSequence(operation, mutation.Origin)
	case *ast.DropSequence:
		return b.applyDropSequence(operation)
	case *ast.CreateExtension:
		return b.applyCreateExtension(operation)
	case *ast.DropExtension:
		return b.applyDropExtension(operation)
	case *ast.SetSearchPath:
		b.applySearchPath(operation)
		return nil
	case *ast.ResetSearchPath:
		b.searchPaths.unresolved = false
		b.setSearchPath(b.searchPaths.start, operation.Local, 0)
		return nil
	case *ast.Comment:
		return b.applyComment(operation)
	}
	if slices.Contains(noOpMutations[:], mutation.Kind()) {
		return nil
	}
	return fmt.Errorf("unknown mutation kind: %d", mutation.Kind())
}

// statementSite locates a migration statement for the diagnostics found while applying
// it.
type statementSite struct {
	// filename is the migration file.
	filename string

	// line is the 1-based line of the statement's first significant token.
	line int
}

// mutationErrorCode maps a rejected schema change to its diagnostic code.
//
// Takes err (error) which is the mutation's error.
//
// Returns string which is Q067 for a duplicate object, Q068 for a missing object, Q078
// for a change to an external object, Q070 for a recovered panic, or Q010 otherwise.
func mutationErrorCode(err error) string {
	switch {
	case errors.Is(err, errDuplicateObject):
		return diag.CodeDuplicateObject
	case errors.Is(err, errUnknownObject):
		return diag.CodeUnknownObject
	case errors.Is(err, errExternalObject):
		return diag.CodeExternalObjectChanged
	case errors.Is(err, fault.ErrPanic):
		return diag.CodeRecoveredPanic
	default:
		return diag.CodeParseError
	}
}

// createsRelation reports whether a mutation kind creates a table or a view, which may
// mend a view broken by an earlier rename or drop.
//
// Takes kind (ast.MutationKind) which is the mutation's kind.
//
// Returns bool which is true for CREATE TABLE and CREATE VIEW.
func createsRelation(kind ast.MutationKind) bool {
	return kind == ast.MutationCreateTable || kind == ast.MutationCreateView
}
