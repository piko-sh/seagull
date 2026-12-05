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

package dialectkit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/sqlmodel"
)

func TestBuiltinTypeAliasesOwnTheirAttributes(t *testing.T) {
	t.Parallel()
	enum := func(name string) sqlmodel.SQLType {
		value := sqlmodel.NewSQLType(sqlmodel.TypeCategoryEnum, name)
		value.EnumValues = []string{"open", "closed"}
		return value
	}
	types := BuiltinTypes([]BuiltinTypeGroup{{Type: enum, Names: [][]string{{"state", "status"}, {"progress"}}}})
	require.Equal(t, types["state"], types["status"])
	types["status"].EnumValues[0] = "modified"
	assert.Equal(t, []string{"open", "closed"}, types["state"].EnumValues)
	assert.Equal(t, "progress", types["progress"].EngineName)
	assert.Equal(t, []string{"open", "closed"}, types["progress"].EnumValues)
}
