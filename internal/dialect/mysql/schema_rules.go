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
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// PrimaryKeyName is the name MySQL and MariaDB give every primary key, which no other
	// key may take.
	PrimaryKeyName = "PRIMARY"

	// ForeignKeyInfix joins a table's name and a number in a MySQL foreign key's name.
	ForeignKeyInfix = "_ibfk_"

	// checkInfix joins a table's name and a number in a MySQL check's name.
	checkInfix = "_chk_"

	// keySuffixes bounds the numbered names MySQL tries for a key.
	keySuffixes = 100

	// nameSeparator joins the parts of a name.
	nameSeparator = "_"
)

// schemaRules names constraints and indexes as MySQL does, naming a unique key after its
// first column, a foreign key t_ibfk_1 and a check t_chk_1, the last two following a
// table rename.
type schemaRules struct{}

// constraintNamer numbers the foreign keys and checks of one statement as MySQL does,
// each on its own.
type constraintNamer struct {
	// foreignKey is the last foreign key number.
	foreignKey int

	// check is the last check number.
	check int
}

var _ dialect.SchemaRules = schemaRules{}

// ConstraintNamer starts numbering a statement's foreign keys and checks after the
// highest numbers the table's generated names hold, or from one for a table the statement
// creates.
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
		switch constraint.Kind {
		case sqlmodel.ConstraintForeignKey:
			if number, generated := GeneratedNumber(constraint.Name, table.Name+ForeignKeyInfix); generated {
				namer.foreignKey = max(namer.foreignKey, number)
			}
		case sqlmodel.ConstraintCheck:
			if number, generated := GeneratedNumber(constraint.Name, table.Name+checkInfix); generated {
				namer.check = max(namer.check, number)
			}
		default:
		}
	}
	return namer
}

// Name names a constraint as MySQL does. A primary key keeps no name of its own.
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
		return KeyName(scope, table, constraint.Columns)
	case sqlmodel.ConstraintCheck:
		namer.check++
		return table.Name + checkInfix + strconv.Itoa(namer.check)
	default:
		namer.foreignKey++
		return table.Name + ForeignKeyInfix + strconv.Itoa(namer.foreignKey)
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
	return KeyName(scope, table, index.Columns)
}

// ImplicitIndexName names the index MySQL creates for a foreign key.
//
// Takes scope (dialect.NameScope) which compares names.
// Takes table (*sqlmodel.Table) which holds the key.
// Takes constraint (*sqlmodel.Constraint) which is the foreign key.
// Takes unnamed (bool) which is true when the migration left the key unnamed.
//
// Returns string which is the index's name.
func (schemaRules) ImplicitIndexName(scope dialect.NameScope, table *sqlmodel.Table, constraint *sqlmodel.Constraint, unnamed bool) string {
	return ImplicitIndexName(scope, table, constraint, unnamed)
}

// RenameGeneratedNames renames the foreign keys and checks whose names MySQL generated
// from a table's name, as renaming the table renames them.
//
// Takes table (*sqlmodel.Table) which is the renamed table, under its old name.
// Takes newName (string) which is its new name.
func (schemaRules) RenameGeneratedNames(table *sqlmodel.Table, newName string) {
	for index := range table.Constraints {
		constraint := &table.Constraints[index]
		infix := ForeignKeyInfix
		switch constraint.Kind {
		case sqlmodel.ConstraintCheck:
			infix = checkInfix
		case sqlmodel.ConstraintForeignKey:
		default:
			continue
		}
		if _, generated := GeneratedNumber(constraint.Name, table.Name+infix); generated {
			constraint.Name = newName + infix + constraint.Name[len(table.Name)+len(infix):]
		}
	}
}

// NamesClash refuses two checks, or two foreign keys, of one table under one name.
//
// Takes left (*sqlmodel.Constraint) which is one constraint.
// Takes right (*sqlmodel.Constraint) which is the other.
//
// Returns bool which is true when the engine refuses the pair.
func (schemaRules) NamesClash(left, right *sqlmodel.Constraint) bool {
	bothForeignKeys := left.Kind == sqlmodel.ConstraintForeignKey && right.Kind == sqlmodel.ConstraintForeignKey
	return left.Kind == sqlmodel.ConstraintCheck && right.Kind == sqlmodel.ConstraintCheck || bothForeignKeys
}

// PrimaryKeyName gives PRIMARY, which only the primary key takes.
//
// Returns string which is PRIMARY.
func (schemaRules) PrimaryKeyName() string {
	return PrimaryKeyName
}

// IndexableView lets only a materialised view carry an index.
//
// Takes kind (sqlmodel.ViewKind) which is the view's kind.
//
// Returns bool which is true for a materialised view.
func (schemaRules) IndexableView(kind sqlmodel.ViewKind) bool {
	return kind == sqlmodel.ViewMaterialized
}

// KeyName names a key after its first column as MySQL and MariaDB do, numbering the name
// from _2 when the table has a key of that name.
//
// Takes scope (dialect.NameScope) which compares names.
// Takes table (*sqlmodel.Table) which holds the key.
// Takes columns ([]string) which are the key's columns.
//
// Returns string which is the name.
func KeyName(scope dialect.NameScope, table *sqlmodel.Table, columns []string) string {
	if len(columns) == 0 {
		return ""
	}
	taken := func(name string) bool {
		return strings.EqualFold(name, PrimaryKeyName) ||
			slices.ContainsFunc(table.Indexes, func(index sqlmodel.Index) bool { return scope.SameName(index.Name, name) }) ||
			slices.ContainsFunc(table.Constraints, func(constraint sqlmodel.Constraint) bool {
				return constraint.Kind == sqlmodel.ConstraintUnique && strings.EqualFold(constraint.Name, name)
			})
	}
	if !taken(columns[0]) {
		return columns[0]
	}
	for number := 2; number < keySuffixes; number++ {
		if name := columns[0] + nameSeparator + strconv.Itoa(number); !taken(name) {
			return name
		}
	}
	return ""
}

// ImplicitIndexName names the index MySQL and MariaDB create for a foreign key, using the
// key's name, or a name based on its first column when the engine generated the key's
// name or an index of the table holds it.
//
// Takes scope (dialect.NameScope) which compares names.
// Takes table (*sqlmodel.Table) which holds the key.
// Takes constraint (*sqlmodel.Constraint) which is the foreign key.
// Takes unnamed (bool) which is true when the migration left the key unnamed.
//
// Returns string which is the index's name.
func ImplicitIndexName(scope dialect.NameScope, table *sqlmodel.Table, constraint *sqlmodel.Constraint, unnamed bool) string {
	name := constraint.Name
	_, generated := GeneratedNumber(name, table.Name+ForeignKeyInfix)
	indexed := slices.ContainsFunc(table.Indexes, func(index sqlmodel.Index) bool { return scope.SameName(index.Name, name) })
	if unnamed || generated || indexed {
		return KeyName(scope, table, constraint.Columns)
	}
	return name
}

// GeneratedNumber reads the number from a name MySQL or MariaDB generated, written as a
// prefix followed by digits.
//
// Takes name (string) which is the name.
// Takes prefix (string) which is the table's name and the infix, or empty.
//
// Returns int which is the number.
// Returns bool which is false when the name is not of that form.
func GeneratedNumber(name, prefix string) (int, bool) {
	if len(name) <= len(prefix) || !strings.EqualFold(name[:len(prefix)], prefix) {
		return 0, false
	}
	number, err := strconv.Atoi(name[len(prefix):])
	return number, err == nil && number > 0
}

// defaultDDLRules lists how MySQL applies DDL to its schema.
//
// Returns dialect.DDLRules which holds MySQL's rules.
func defaultDDLRules() dialect.DDLRules {
	var rules dialect.DDLRules
	rules.ChecksRecordReadColumns = true
	rules.ForeignKeysNeedIndexes = true
	rules.KeyNamesAreIndexNames = true
	rules.CopiedTablesKeepIndexes = true
	rules.ConstraintNamesPerDatabase = true
	rules.ChecksHoldColumns = true
	rules.ViewsStayInTheirDatabase = true
	rules.RedefinedKeyColumnsStayNotNull = true
	return rules
}
