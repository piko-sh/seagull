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

package ast

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/sqlmodel"
)

func TestMutationKindIsValid(t *testing.T) {
	t.Parallel()

	assert.True(t, MutationCreateTable.IsValid())
	assert.True(t, MutationKillMutation.IsValid())
	assert.True(t, MutationDetachPartition.IsValid())
	assert.False(t, mutationKindCount.IsValid())
}

func TestNewFunctionDefinition(t *testing.T) {
	t.Parallel()

	function := sqlmodel.NewFunction(nil, sqlmodel.SQLType{}, sqlmodel.FunctionNullableNeverNull)
	definition := NewFunctionDefinition(function)

	assert.Same(t, function, definition.Function)
	assert.Nil(t, definition.Body)
	assert.Empty(t, definition.BodyParameters)
}

func TestNewFunctionReference(t *testing.T) {
	t.Parallel()

	definition := NewFunctionReference("reporting", "refresh_totals")

	require.NotNil(t, definition)
	want := &sqlmodel.Function{}
	want.Name = "refresh_totals"
	want.Schema = "reporting"
	want.NullableBehaviour = sqlmodel.FunctionNullableCalledOnNull
	assert.Equal(t, want, definition.Function)
	assert.Nil(t, definition.Body)
	assert.Empty(t, definition.BodyParameters)
}

func TestSchemaChangeDerivesItsKindFromItsOperation(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		op   SchemaOp
		kind MutationKind
	}{
		{&CreateTable{}, MutationCreateTable},
		{&RenameColumn{}, MutationAlterTableRenameColumn},
		{&RelationMetadata{}, MutationAlterTableAlterColumn},
	} {
		change := NewSchemaChange(testCase.op)
		assert.Same(t, testCase.op, change.Op)
		assert.Equal(t, testCase.kind, change.Kind())
	}
	assert.False(t, (&SchemaChange{}).Kind().IsValid())
}

func TestObjectKindString_NamesEachKind(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		want string
		kind ObjectKind
	}{
		{name: "the zero value applies to any object", kind: ObjectKindAny, want: "any"},
		{name: "table", kind: ObjectKindTable, want: "table"},
		{name: "view", kind: ObjectKindView, want: "view"},
		{name: "sequence", kind: ObjectKindSequence, want: "sequence"},
		{name: "an undeclared value gives its number", kind: ObjectKind(200), want: "ObjectKind(200)"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, testCase.want, testCase.kind.String())
		})
	}
}

func TestNewIndexCopiesTheColumns(t *testing.T) {
	t.Parallel()

	columns := []string{"a", "b"}
	index := NewIndex("idx", columns, false, false)
	columns[0] = "changed"

	assert.Equal(t, []string{"a", "b"}, index.Columns)
}
