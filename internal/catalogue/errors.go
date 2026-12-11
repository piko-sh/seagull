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
	"errors"
	"fmt"
)

const (
	// tableNotFoundFormat describes a table a mutation names that the schemas searched do
	// not hold, given the table's name and the schemas.
	tableNotFoundFormat = "table %s not found in schema %s"

	// relationExistsFormat describes a relation a mutation names onto a name a relation of
	// the schema already holds, given the qualified name.
	relationExistsFormat = "relation %s already exists"

	// constraintExistsFormat describes a constraint named onto a name another constraint of
	// the table holds.
	constraintExistsFormat = "constraint %s already exists in table %s"
)

var (
	// errUncertainTypePath marks an unqualified type whose path may select another object.
	errUncertainTypePath = errors.New("the effective type search path is unknown")

	// errRelationRowType marks an attempt to alter or drop a relation-owned row type.
	errRelationRowType = errors.New("a relation owns the type")

	// errDependentType marks a type whose owner or dependent column prevents its drop.
	errDependentType = errors.New("a dependent object requires the type")

	// errTypeCommentKind marks an existing descriptor that cannot be commented on as a type.
	errTypeCommentKind = errors.New("COMMENT ON TYPE refuses this kind of object")

	// errDuplicateObject marks a mutation that creates, renames or moves an object, a column
	// or an enum value onto a name one already holds, which the engine refuses.
	errDuplicateObject = errors.New("the object already exists")

	// errUnknownObject marks a mutation that changes an object, a column or an enum value
	// that does not exist, or an object of another kind than the statement names, which the
	// engine refuses.
	errUnknownObject = errors.New("the object does not exist")

	// errExternalObject marks a migration attempt to create, change or drop an object
	// declared by an external schema.
	errExternalObject = errors.New("an external schema declares the object")

	// errMalformedMutation marks a mutation that lacks what its kind needs, such as a
	// partition mutation that names no parent table.
	errMalformedMutation = errors.New("the mutation is incomplete")

	// errPartitionCycle marks a partition attached where it would become a partition of
	// itself, directly or through the tables it partitions.
	errPartitionCycle = errors.New("the partition would partition itself")

	// errAlreadyPartition marks a table attached as a partition while it partitions another
	// table already.
	errAlreadyPartition = errors.New("the table is a partition already")

	// errKeyColumnNotNull marks a mutation that would let a primary key's column hold NULL,
	// which the engine refuses.
	errKeyColumnNotNull = errors.New("the column is in a primary key")

	// errNullableNeedsDefault marks a change of a Nullable column to a non-Nullable type
	// with no default to replace its NULLs, which ClickHouse refuses.
	errNullableNeedsDefault = errors.New("the column needs a default to replace its NULLs")

	// errCheckUsesColumn marks renaming or dropping a column a check reads, which MySQL
	// refuses.
	errCheckUsesColumn = errors.New("a check constraint uses the column")

	// errColumnRead marks dropping a column a check, foreign key or generated column of
	// another column or of the table reads, which SQLite refuses.
	errColumnRead = errors.New("a clause of the table reads the column")

	// errViewColumnList marks a view whose declared column list has a length the engine
	// refuses for the columns its query gives once a star is expanded.
	errViewColumnList = errors.New("the view's column list does not fit its query")

	// errViewMove marks a view moved to another database, which MySQL and MariaDB refuse.
	errViewMove = errors.New("the view stays in its database")

	// errViewIndexed marks an index on a plain view, which every engine refuses, as only a
	// table or a materialized view carries an index.
	errViewIndexed = errors.New("the relation is a view")

	// errIncorrectIndexName marks an index, a key or the index behind a foreign key named
	// PRIMARY, which MySQL and MariaDB keep for the primary key.
	errIncorrectIndexName = errors.New("the name is not a name an index may take")

	// errKeyConstraintDrop marks a DROP CONSTRAINT of a primary key or unique constraint,
	// which SQLite refuses.
	errKeyConstraintDrop = errors.New("the constraint may not be dropped")

	// errNotNullTaken marks a NOT NULL constraint added under a new name to a column whose
	// NOT NULL constraint has another, which PostgreSQL refuses.
	errNotNullTaken = errors.New("the column has a NOT NULL constraint already")

	// errReferencedColumn marks dropping a column a foreign key references without CASCADE,
	// which the PostgreSQL family refuses.
	errReferencedColumn = errors.New("a foreign key references the column")
)

// mutationError is a mutation the catalogue refuses, holding the sentinel that says why,
// and the message that names the objects involved.
type mutationError struct {
	// reason is the sentinel the error matches.
	reason error

	// message names the objects and says what is wrong.
	message string
}

// Error returns the message, which names the objects involved.
//
// Returns string which is the message.
func (err *mutationError) Error() string {
	return err.message
}

// Unwrap returns the sentinel that says why the mutation was refused.
//
// Returns error which is the sentinel.
func (err *mutationError) Unwrap() error {
	return err.reason
}

// refused returns an error for a mutation the catalogue refuses, matching a sentinel and
// carrying a message that names the objects involved.
//
// Takes reason (error) which is the sentinel the error matches.
// Takes format (string) which is the message format.
// Takes arguments (...any) which fill the format.
//
// Returns error which is the *mutationError.
func refused(reason error, format string, arguments ...any) error {
	return &mutationError{reason: reason, message: fmt.Sprintf(format, arguments...)}
}

// duplicateObject returns an error for a mutation onto a name an object, a column or an
// enum value already holds.
//
// Takes format (string) which is the message format.
// Takes arguments (...any) which fill the format.
//
// Returns error which matches errDuplicateObject.
func duplicateObject(format string, arguments ...any) error {
	return refused(errDuplicateObject, format, arguments...)
}

// unknownObject returns an error for a mutation of an object, a column or an enum value
// that does not exist.
//
// Takes format (string) which is the message format.
// Takes arguments (...any) which fill the format.
//
// Returns error which matches errUnknownObject.
func unknownObject(format string, arguments ...any) error {
	return refused(errUnknownObject, format, arguments...)
}
