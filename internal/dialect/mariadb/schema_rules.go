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

package mariadb

import (
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/sqlmodel"
)

// checkPrefix starts the name of a MariaDB check declared on its table.
const checkPrefix = "CONSTRAINT_"

// schemaRules names MariaDB constraints and indexes.
//
// Keys follow MySQL naming. An unnamed table check uses CONSTRAINT_ followed by the first
// available number. An unnamed foreign key uses its number alone and keeps that name
// across a table rename.
type schemaRules struct{}

// constraintNamer numbers the foreign keys and checks of one statement as MariaDB does.
type constraintNamer struct {
	// foreignKey is the last foreign key number.
	foreignKey int

	// check is the last check number tried.
	check int
}

var _ dialect.SchemaRules = schemaRules{}

// ConstraintNamer starts numbering a statement's foreign keys after the highest number a
// foreign key of the table holds, or from one for a table the statement creates. Checks
// are numbered from one in every statement.
//
// Takes table (*sqlmodel.Table) which is the table.
// Takes creating (bool) which is true when the statement creates the table.
//
// Returns dialect.ConstraintNamer which names the statement's constraints.
func (schemaRules) ConstraintNamer(table *sqlmodel.Table, creating bool) dialect.ConstraintNamer {
	namer := &constraintNamer{foreignKey: 0, check: 0}
	if creating {
		return namer
	}
	for _, constraint := range table.Constraints {
		if constraint.Kind != sqlmodel.ConstraintForeignKey {
			continue
		}
		if number, generated := mysql.GeneratedNumber(constraint.Name, ""); generated {
			namer.foreignKey = max(namer.foreignKey, number)
		}
	}
	return namer
}

// Name names a constraint as MariaDB does. A primary key keeps no name of its own.
//
// Takes scope (dialect.NameScope) which compares names.
// Takes table (*sqlmodel.Table) which holds the constraint.
// Takes constraint (*sqlmodel.Constraint) which is the constraint.
//
// Returns string which is the name.
func (namer *constraintNamer) Name(scope dialect.NameScope, table *sqlmodel.Table, constraint *sqlmodel.Constraint, _ []string) string {
	switch constraint.Kind {
	case sqlmodel.ConstraintPrimaryKey:
		return ""
	case sqlmodel.ConstraintUnique:
		return mysql.KeyName(scope, table, constraint.Columns)
	case sqlmodel.ConstraintCheck:
		return namer.checkName(table)
	default:
		namer.foreignKey++
		return strconv.Itoa(namer.foreignKey)
	}
}

// checkName names a check declared on its table as CONSTRAINT_ and the first number from
// the statement's counter on that no check of the table uses.
//
// Takes table (*sqlmodel.Table) which holds the check.
//
// Returns string which is the name.
func (namer *constraintNamer) checkName(table *sqlmodel.Table) string {
	for {
		namer.check++
		name := checkPrefix + strconv.Itoa(namer.check)
		if !slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
			return constraint.Kind == sqlmodel.ConstraintCheck && strings.EqualFold(constraint.Name, name)
		}) {
			return name
		}
	}
}

// NameIndex names an index after its first column as MySQL does.
//
// Takes scope (dialect.NameScope) which compares names.
// Takes table (*sqlmodel.Table) which the index is on.
// Takes index (*sqlmodel.Index) which is the index.
//
// Returns string which is the name.
func (schemaRules) NameIndex(scope dialect.NameScope, table *sqlmodel.Table, index *sqlmodel.Index, _ []string) string {
	return mysql.KeyName(scope, table, index.Columns)
}

// ImplicitIndexName names the index MariaDB creates for a foreign key, as MySQL does.
//
// Takes scope (dialect.NameScope) which compares names.
// Takes table (*sqlmodel.Table) which holds the key.
// Takes constraint (*sqlmodel.Constraint) which is the foreign key.
// Takes unnamed (bool) which is true when the migration left the key unnamed.
//
// Returns string which is the index's name.
func (schemaRules) ImplicitIndexName(scope dialect.NameScope, table *sqlmodel.Table, constraint *sqlmodel.Constraint, unnamed bool) string {
	return mysql.ImplicitIndexName(scope, table, constraint, unnamed)
}

// RenameGeneratedNames renames nothing, as MariaDB names neither a check nor a foreign
// key after its table.
func (schemaRules) RenameGeneratedNames(_ *sqlmodel.Table, _ string) {}

// NamesClash refuses two foreign keys of one table under one name, and a check the table
// declares with any other constraint but the primary key. A check a column declares,
// which MariaDB names after the column, may share its name with a key.
//
// Takes left (*sqlmodel.Constraint) which is one constraint.
// Takes right (*sqlmodel.Constraint) which is the other.
//
// Returns bool which is true when the engine refuses the pair.
func (schemaRules) NamesClash(left, right *sqlmodel.Constraint) bool {
	bothForeignKeys := left.Kind == sqlmodel.ConstraintForeignKey && right.Kind == sqlmodel.ConstraintForeignKey
	tableCheck := func(constraint *sqlmodel.Constraint) bool {
		return constraint.Kind == sqlmodel.ConstraintCheck && len(constraint.Columns) == 0
	}
	primary := left.Kind == sqlmodel.ConstraintPrimaryKey || right.Kind == sqlmodel.ConstraintPrimaryKey
	return (tableCheck(left) || tableCheck(right)) && !primary || bothForeignKeys
}

// PrimaryKeyName gives PRIMARY, which only the primary key takes.
//
// Returns string which is PRIMARY.
func (schemaRules) PrimaryKeyName() string {
	return mysql.PrimaryKeyName
}

// IndexableView lets only a materialised view carry an index.
//
// Takes kind (sqlmodel.ViewKind) which is the view's kind.
//
// Returns bool which is true for a materialised view.
func (schemaRules) IndexableView(kind sqlmodel.ViewKind) bool {
	return kind == sqlmodel.ViewMaterialized
}

// ddlRules changes MySQL's DDL rules to MariaDB's.
//
// Takes rules (*dialect.DDLRules) which starts as MySQL's.
func ddlRules(rules *dialect.DDLRules) {
	rules.ChecksRecordReadColumns = false
	rules.ConstraintNamesPerDatabase = false
	rules.ChecksHoldColumns = false
	rules.ColumnChecksBelongToColumn = true
}
