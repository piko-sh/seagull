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

package cockroachdb

import (
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// labelPrimaryKey ends the name of a primary key.
	labelPrimaryKey = "pkey"

	// labelUnique ends the name of a unique constraint or unique index.
	labelUnique = "key"

	// labelIndex ends the name of an index.
	labelIndex = "idx"

	// labelForeignKey ends the name of a foreign key.
	labelForeignKey = "fkey"

	// labelCheck starts the name of a check.
	labelCheck = "check"

	// nameSeparator joins the parts of a name.
	nameSeparator = "_"
)

// schemaRules names constraints and indexes as CockroachDB does, such as t_pkey, t_a_key,
// t_a_fkey, check_a and t_a_idx, numbered unique in the table.
type schemaRules struct{}

// constraintNamer names the constraints of one statement as CockroachDB does.
type constraintNamer struct{}

var _ dialect.SchemaRules = schemaRules{}

// ConstraintNamer returns CockroachDB's namer, which keeps no numbering of its own.
//
// Returns dialect.ConstraintNamer which names the statement's constraints.
func (schemaRules) ConstraintNamer(_ *sqlmodel.Table, _ bool) dialect.ConstraintNamer {
	return constraintNamer{}
}

// Name names a constraint as CockroachDB does.
//
// Takes scope (dialect.NameScope) which compares names.
// Takes table (*sqlmodel.Table) which holds the constraint.
// Takes constraint (*sqlmodel.Constraint) which is the constraint.
// Takes references ([]string) which are the columns a check reads, in order and with
// repeats.
//
// Returns string which is the name.
func (constraintNamer) Name(scope dialect.NameScope, table *sqlmodel.Table, constraint *sqlmodel.Constraint, references []string) string {
	switch constraint.Kind {
	case sqlmodel.ConstraintPrimaryKey:
		return freeName(scope, table, table.Name+nameSeparator+labelPrimaryKey, "")
	case sqlmodel.ConstraintUnique:
		return freeName(scope, table, table.Name+nameSeparator+strings.Join(constraint.Columns, nameSeparator)+nameSeparator+labelUnique, "")
	case sqlmodel.ConstraintForeignKey:
		return freeName(scope, table, table.Name+nameSeparator+strings.Join(constraint.Columns, nameSeparator)+nameSeparator+labelForeignKey, nameSeparator)
	default:
		return freeName(scope, table, strings.Join(append([]string{labelCheck}, references...), nameSeparator), "")
	}
}

// NameIndex names an index as CockroachDB does, after its elements and whether it is
// unique.
//
// Takes scope (dialect.NameScope) which compares names.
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
	label := labelIndex
	if index.IsUnique {
		label = labelUnique
	}
	return freeName(scope, table, table.Name+nameSeparator+strings.Join(postgres.IndexElementNames(elements), nameSeparator)+nameSeparator+label, "")
}

// ImplicitIndexName keeps the key's name, as CockroachDB creates no index for a foreign
// key the catalogue records.
//
// Takes constraint (*sqlmodel.Constraint) which is the foreign key.
//
// Returns string which is the key's name.
func (schemaRules) ImplicitIndexName(_ dialect.NameScope, _ *sqlmodel.Table, constraint *sqlmodel.Constraint, _ bool) string {
	return constraint.Name
}

// RenameGeneratedNames renames nothing, as a CockroachDB name keeps its table's old name.
func (schemaRules) RenameGeneratedNames(_ *sqlmodel.Table, _ string) {}

// NamesClash refuses two constraints of one table under one name unless either is a NOT
// NULL constraint.
//
// Takes left (*sqlmodel.Constraint) which is one constraint.
// Takes right (*sqlmodel.Constraint) which is the other.
//
// Returns bool which is true when the engine refuses the pair.
func (schemaRules) NamesClash(left, right *sqlmodel.Constraint) bool {
	return left.Kind != sqlmodel.ConstraintNotNull && right.Kind != sqlmodel.ConstraintNotNull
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

// freeName numbers a name until no constraint or index of the table holds it, as
// CockroachDB does.
//
// Takes scope (dialect.NameScope) which compares names.
// Takes table (*sqlmodel.Table) which is the table.
// Takes base (string) which is the name.
// Takes separator (string) which goes before the number.
//
// Returns string which is the free name.
func freeName(scope dialect.NameScope, table *sqlmodel.Table, base, separator string) string {
	taken := func(name string) bool {
		return slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool { return scope.SameName(constraint.Name, name) }) ||
			slices.ContainsFunc(table.Indexes, func(index sqlmodel.Index) bool { return scope.SameName(index.Name, name) })
	}
	name := base
	for number := 1; taken(name); number++ {
		name = base + separator + strconv.Itoa(number)
	}
	return name
}

// versionedDDLRules records the qualified descriptor restrictions verified on CockroachDB
// 26.4.0. Earlier and later releases remain unclassified.
//
// Takes rules (*dialect.DDLRules) which receives the version-dependent rules.
// Takes version (dialect.ServerVersion) which is the target server's version.
func versionedDDLRules(rules *dialect.DDLRules, version dialect.ServerVersion) {
	const testedMajor, testedMinor = 26, 4
	measured := version == (dialect.ServerVersion{Major: testedMajor, Minor: testedMinor, Patch: 0})
	rules.CheckQualifiedTypeCommentKind = measured
	rules.ProtectsEnumArrayNames = measured
	rules.TypeCommentsUseSessionPath = measured
	rules.RefusesRecordColumns = measured
	rules.RelationRowTypes = 0
	rules.RequiredStoredType = sqlmodel.TableName{}
	rules.EnumCommentIdentifierAlias = ""
	rules.ReadOnlyEnumSchema = ""
	rules.ProtectedCatalogTypeArray = ""
	if measured {
		rules.EnumCommentIdentifierAlias = "integer"
		rules.ReadOnlyEnumSchema = "pg_catalog"
		rules.ProtectedCatalogTypeArray = "_int4"
		rules.RequiredStoredType = sqlmodel.TableName{Schema: "pg_catalog", Name: "integer"}
		rules.RelationRowTypes = dialect.TableRowType | dialect.ViewRowType | dialect.MaterializedViewRowType
	}
}

// ddlRules changes PostgreSQL's DDL rules to CockroachDB's.
//
// Takes rules (*dialect.DDLRules) which starts as PostgreSQL's.
func ddlRules(rules *dialect.DDLRules) {
	rules.AddedPrimaryKeyReplacesHidden = true
	rules.ColumnCommentsOnTablesOnly = true
	rules.PrimaryKeyColumnsUndroppable = true
	rules.ViewCommentsReachMaterialized = true
	rules.ReplacedPrimaryKeyKeepsName = true
	rules.UniqueIndexesAreConstraints = true
	rules.RepeatedKeysShareIndex = false
	rules.CopiedKeysRenamed = false
	rules.NotNullConstraintsNamed = false
}
