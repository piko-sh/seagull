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

package clickhouse

import (
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// SpreadArgument returns the tuple an untuple(t) item spreads into one column per
// element.
//
// Takes expression (ast.Expression) which is the item's expression.
//
// Returns ast.Expression which is the tuple.
// Returns bool which is false for any other item.
func (*Dialect) SpreadArgument(expression ast.Expression) (ast.Expression, bool) {
	call, isCall := expression.(*ast.FunctionCallExpression)
	if !isCall || call == nil || !strings.EqualFold(call.FunctionName, functionUntuple) || len(call.Arguments) != 1 {
		return nil, false
	}
	return call.Arguments[0], true
}

// SpreadNames names the columns produced by untuple.
//
// An alias qualifies each element name or one-based position. Without an alias the
// analysis uses each element's own name.
//
// Takes alias (string) which is the item's alias, or empty.
// Takes tuple (sqlmodel.SQLType) which is the tuple's type.
//
// Returns []string which holds a name per element.
func (*Dialect) SpreadNames(alias string, tuple sqlmodel.SQLType) []string {
	unnamed := isUnnamedTuple(&tuple)
	names := make([]string, len(tuple.StructFields))
	for index := range tuple.StructFields {
		element := tuple.StructFields[index].Name
		if unnamed {
			element = strconv.Itoa(index + 1)
			if alias == "" {
				element = synthesiseAnonymousFieldName(index + 1)
			}
		}
		names[index] = element
		if alias != "" {
			names[index] = alias + "." + element
		}
	}
	return names
}
