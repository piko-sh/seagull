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
	"strconv"
	"strings"
	"unicode/utf8"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// NameBytes is the most bytes PostgreSQL and CockroachDB keep of a name.
	NameBytes = 63

	// additionBytes bounds the joined column names PostgreSQL builds a name from.
	additionBytes = 2*(NameBytes+1) - 1

	// labelPrimaryKey ends the name of a primary key.
	labelPrimaryKey = "pkey"

	// labelUnique ends the name of a unique constraint.
	labelUnique = "key"

	// labelIndex ends the name of an index.
	labelIndex = "idx"

	// labelForeignKey ends the name of a foreign key.
	labelForeignKey = "fkey"

	// labelCheck ends the name of a check.
	labelCheck = "check"

	// labelNotNull ends the name of a NOT NULL constraint.
	labelNotNull = "not_null"

	// nameSeparator joins the parts of a name.
	nameSeparator = "_"
)

// schemaRules names constraints and indexes as PostgreSQL does, such as t_pkey, t_a_key,
// t_a_fkey, t_a_check and t_a_idx, cut to 63 bytes and numbered unique in the schema.
type schemaRules struct{}

// constraintNamer names the constraints of one statement as PostgreSQL does.
type constraintNamer struct{}

var _ dialect.SchemaRules = schemaRules{}

// ConstraintNamer returns PostgreSQL's namer, which keeps no numbering of its own.
//
// Returns dialect.ConstraintNamer which names the statement's constraints.
func (schemaRules) ConstraintNamer(_ *sqlmodel.Table, _ bool) dialect.ConstraintNamer {
	return constraintNamer{}
}

// Name names a constraint as PostgreSQL does.
//
// Takes scope (dialect.NameScope) which answers what the catalogue holds.
// Takes table (*sqlmodel.Table) which holds the constraint.
// Takes constraint (*sqlmodel.Constraint) which is the constraint.
// Takes references ([]string) which are the columns a check reads.
//
// Returns string which is the name.
func (constraintNamer) Name(scope dialect.NameScope, table *sqlmodel.Table, constraint *sqlmodel.Constraint, references []string) string {
	switch constraint.Kind {
	case sqlmodel.ConstraintPrimaryKey:
		return relationName(scope, table, "", labelPrimaryKey, true)
	case sqlmodel.ConstraintUnique:
		return relationName(scope, table, nameAddition(constraint.Columns), labelUnique, true)
	case sqlmodel.ConstraintForeignKey:
		return constraintOnlyName(scope, table, nameAddition(constraint.Columns), labelForeignKey)
	case sqlmodel.ConstraintNotNull:
		return constraintOnlyName(scope, table, constraint.Columns[0], labelNotNull)
	default:
		column := ""
		if distinct := distinctNames(references); len(distinct) == 1 {
			column = distinct[0]
		}
		return constraintOnlyName(scope, table, column, labelCheck)
	}
}

// NameIndex names an index as PostgreSQL does, after its elements.
//
// Takes scope (dialect.NameScope) which answers what the catalogue holds.
// Takes table (*sqlmodel.Table) which the index is on.
// Takes index (*sqlmodel.Index) which is the index.
// Takes elements ([]string) which name the index's elements, or are nil to use its
// columns.
//
// Returns string which is the name.
func (schemaRules) NameIndex(scope dialect.NameScope, table *sqlmodel.Table, index *sqlmodel.Index, elements []string) string {
	if len(elements) == 0 {
		elements = index.Columns
	}
	return relationName(scope, table, nameAddition(IndexElementNames(elements)), labelIndex, false)
}

// ImplicitIndexName keeps the key's name, as PostgreSQL creates no index for a foreign
// key.
//
// Takes constraint (*sqlmodel.Constraint) which is the foreign key.
//
// Returns string which is the key's name.
func (schemaRules) ImplicitIndexName(_ dialect.NameScope, _ *sqlmodel.Table, constraint *sqlmodel.Constraint, _ bool) string {
	return constraint.Name
}

// RenameGeneratedNames renames nothing, as a PostgreSQL name keeps its table's old name.
func (schemaRules) RenameGeneratedNames(_ *sqlmodel.Table, _ string) {}

// NamesClash refuses any two constraints of one table under one name.
//
// Returns bool which is always true.
func (schemaRules) NamesClash(_ *sqlmodel.Constraint, _ *sqlmodel.Constraint) bool {
	return true
}

// PrimaryKeyName gives no reserved name.
//
// Returns string which is always empty.
func (schemaRules) PrimaryKeyName() string {
	return ""
}

// IndexableView lets only a materialised view carry an index.
//
// Takes kind (sqlmodel.ViewKind) which is the view's kind.
//
// Returns bool which is true for a materialised view.
func (schemaRules) IndexableView(kind sqlmodel.ViewKind) bool {
	return kind == sqlmodel.ViewMaterialized
}

// relationName chooses the name of an index, or of the key an index backs, as
// PostgreSQL's ChooseRelationName does. The name is free among the schema's relations
// and, for a key, its constraints, numbering the label until it is.
//
// Takes scope (dialect.NameScope) which answers what the catalogue holds.
// Takes table (*sqlmodel.Table) which the index is on.
// Takes addition (string) which is the joined column names, or empty.
// Takes label (string) which ends the name.
// Takes constraint (bool) which is true when the name is also a constraint's.
//
// Returns string which is the name.
func relationName(scope dialect.NameScope, table *sqlmodel.Table, addition, label string, constraint bool) string {
	for pass := 0; ; pass++ {
		name := objectName(table.Name, addition, numberedLabel(label, pass))
		if !scope.RelationNamed(table, name) && (!constraint || !scope.ConstraintNamed(table, name)) {
			return name
		}
	}
}

// constraintOnlyName chooses the name of a check, foreign key or NOT NULL constraint as
// PostgreSQL's ChooseConstraintName does, so it is free among the schema's constraints.
//
// Takes scope (dialect.NameScope) which answers what the catalogue holds.
// Takes table (*sqlmodel.Table) which holds the constraint.
// Takes addition (string) which is the column part, or empty.
// Takes label (string) which ends the name.
//
// Returns string which is the name.
func constraintOnlyName(scope dialect.NameScope, table *sqlmodel.Table, addition, label string) string {
	for pass := 0; ; pass++ {
		name := objectName(table.Name, addition, numberedLabel(label, pass))
		if !scope.ConstraintNamed(table, name) {
			return name
		}
	}
}

// distinctNames returns names without repeats, in the order each first appears.
//
// Takes names ([]string) which are the names.
//
// Returns []string which holds each once.
func distinctNames(names []string) []string {
	var distinct []string
	for _, name := range names {
		if !slices.Contains(distinct, name) {
			distinct = append(distinct, name)
		}
	}
	return distinct
}

// IndexElementNames makes the names of an index's elements unique by numbering a repeat,
// as PostgreSQL and CockroachDB do.
//
// Takes elements ([]string) which name the elements.
//
// Returns []string which holds the unique names.
func IndexElementNames(elements []string) []string {
	names := make([]string, 0, len(elements))
	for _, original := range elements {
		name := original
		for number := 1; slices.Contains(names, name); number++ {
			suffix := strconv.Itoa(number)
			name = clipBytes(original, NameBytes-len(suffix)) + suffix
		}
		names = append(names, name)
	}
	return names
}

// nameAddition joins column names as PostgreSQL does for a name, stopping once the result
// is longer than a name may be.
//
// Takes names ([]string) which are the column names.
//
// Returns string which is the joined names.
func nameAddition(names []string) string {
	var joined strings.Builder
	for _, name := range names {
		if joined.Len() > 0 {
			joined.WriteString(nameSeparator)
		}
		joined.WriteString(name)
		if joined.Len() > NameBytes {
			break
		}
	}
	result := joined.String()
	if len(result) > additionBytes {
		result = result[:additionBytes]
	}
	return result
}

// objectName builds a name from a table name, an optional addition and a label as
// PostgreSQL's makeObjectName does, cutting the longer part first so that the whole fits
// in 63 bytes.
//
// Takes first (string) which is the table's name.
// Takes second (string) which is the addition, or empty.
// Takes label (string) which ends the name.
//
// Returns string which is the name.
func objectName(first, second, label string) string {
	first = clipBytes(first, NameBytes)
	overhead := len(label) + 1
	if second != "" {
		overhead++
	}
	available := NameBytes - overhead
	firstLength, secondLength := len(first), len(second)
	for firstLength+secondLength > available {
		if firstLength > secondLength {
			firstLength--
		} else {
			secondLength--
		}
	}
	name := clipBytes(first, firstLength)
	if second != "" {
		name += nameSeparator + clipBytes(second, secondLength)
	}
	return name + nameSeparator + label
}

// numberedLabel appends a number after the unnumbered label has been tried.
//
// Takes label (string) which is the label.
// Takes pass (int) which counts the names already tried.
//
// Returns string which is the label, numbered when pass is positive.
func numberedLabel(label string, pass int) string {
	if pass == 0 {
		return label
	}
	return label + strconv.Itoa(pass)
}

// clipBytes cuts a name to at most a number of bytes without splitting a character.
//
// Takes name (string) which is the name.
// Takes limit (int) which is the most bytes to keep.
//
// Returns string which is the cut name.
func clipBytes(name string, limit int) string {
	if len(name) <= limit {
		return name
	}
	for limit > 0 && !utf8.RuneStart(name[limit]) {
		limit--
	}
	return name[:limit]
}

// defaultDDLRules lists how PostgreSQL applies DDL to its schema.
//
// Returns dialect.DDLRules which holds PostgreSQL's rules.
func defaultDDLRules() dialect.DDLRules {
	return dialect.DDLRules{
		MissingForeignKeyTargetsRefused:  true,
		AddConstraintRefusesTakenName:    false,
		DropConstraintRefusesUnknown:     false,
		RedefinitionKeepsUnstated:        false,
		NonNullRedefinitionNeedsDefault:  false,
		CopiedTablesKeepComment:          false,
		DropTableDropsView:               false,
		ColumnChecksBelongToColumn:       false,
		AddedPrimaryKeyReplacesHidden:    false,
		ColumnCommentsOnTablesOnly:       false,
		PrimaryKeyColumnsUndroppable:     false,
		ViewCommentsReachMaterialized:    false,
		RelationRowTypes:                 dialect.TableRowType | dialect.ViewRowType | dialect.MaterializedViewRowType,
		RefusesRecordColumns:             false,
		CheckQualifiedTypeCommentKind:    false,
		ProtectsEnumArrayNames:           false,
		EnumCommentIdentifierAlias:       "",
		RequiredStoredType:               sqlmodel.TableName{},
		ReadOnlyEnumSchema:               "",
		ProtectedCatalogTypeArray:        "",
		TypeCommentsUseSessionPath:       true,
		ChecksRecordReadColumns:          true,
		ForeignKeysNeedIndexes:           false,
		KeyNamesAreIndexNames:            false,
		PrimaryKeyConstraintRecorded:     true,
		ReplacedPrimaryKeyKeepsName:      false,
		RepeatedKeysShareIndex:           true,
		CopiedKeysRenamed:                true,
		CopiedTablesKeepIndexes:          false,
		ConstraintNamesPerDatabase:       false,
		ChecksHoldColumns:                false,
		NotNullConstraintsNamed:          true,
		UniqueIndexesAreConstraints:      false,
		ViewsStayInTheirDatabase:         false,
		ReferencedColumnDropNeedsCascade: true,
		CreateTableIsAtomic:              true,
		AlterColumnNeedsColumn:           true,
		KeyColumnsRefuseDropNotNull:      true,
		RedefinedKeyColumnsStayNotNull:   false,
	}
}
