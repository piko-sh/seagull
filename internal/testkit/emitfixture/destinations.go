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

package emitfixture

import (
	"maps"

	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/gotypes"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Mappings adds fixture destinations to a copy of the base mappings. A nil query or
// invalid Go type override causes a panic.
//
// Fixture overrides specify the complete Go type, including array dimensions.
//
// Takes base (*gotypes.MappingTable) which supplies the mappings to copy, or nil for an
// empty table.
// Takes queries (...*sqlmodel.AnalysedQuery) which supplies the output columns and
// parameters to map.
//
// Returns *gotypes.MappingTable which holds a copy with the fixture destinations.
func Mappings(base *gotypes.MappingTable, queries ...*sqlmodel.AnalysedQuery) *gotypes.MappingTable {
	var result gotypes.MappingTable
	if base != nil {
		result = *base
	}
	result.Destinations = maps.Clone(result.Destinations)
	add := func(decl *sqlmodel.TypeDeclaration, sqlType *sqlmodel.SQLType) {
		if decl == nil {
			return
		}
		chosen, problem := gotypes.ParseGoTypeOverride(decl.Text)
		if problem != "" {
			panic("invalid emission fixture type " + decl.Text + ": " + problem)
		}
		if result.Destinations == nil {
			result.Destinations = make(gomodel.Destinations)
		}
		result.Set(decl, sqlType, chosen)
	}
	for _, query := range queries {
		for i := range query.OutputColumns {
			column := &query.OutputColumns[i]
			add(column.Declaration, &column.SQLType)
		}
		for i := range query.Parameters {
			parameter := &query.Parameters[i]
			sqlType := &parameter.SQLType
			if parameter.IsSlice {
				sqlType = nil
			}
			add(parameter.Declaration, sqlType)
		}
	}
	return &result
}
