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

package resolve

import (
	"context"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// nullPointless marks a parameter a condition compares with an operator that a NULL
	// operand never satisfies, such as = or <, so passing NULL is no use there.
	nullPointless nullUse = 1 << iota

	// nullMeaningful marks a parameter read anywhere else, such as a test for NULL, an
	// argument of COALESCE or another call, or a comparison whose result is itself a value.
	nullMeaningful

	// nullMatches marks a parameter compared by an operator that takes NULL as a value, such
	// as IS NOT DISTINCT FROM, with a value that may be NULL, so NULL is one of the values
	// to look for.
	nullMatches

	// nullMatchesCast marks a parameter compared in that way through a cast.
	nullMatchesCast
)

// nullUse says what passing NULL for a parameter means to the expressions that read it.
type nullUse uint8

// comparedNullability gathers, while a query's parameters are typed, what their
// comparisons say about NULL. It is settled once every use is known, because a use in one
// part of a query can give NULL a meaning that the others do not.
type comparedNullability struct {
	// columns holds the number of each parameter compared with a nullable column.
	columns map[int]bool

	// uncast holds the number of each parameter with a use no cast types.
	uncast map[int]bool
}

// nullUseWalk records what NULL means for the parameters the expressions of one query
// read. An expression reachable along several paths, as a lambda's binding is when it is
// also an argument of the call that binds it, is read once.
type nullUseWalk struct {
	// resolver reads the dialect's operators.
	resolver *TypeResolver

	// collected receives the uses.
	collected *comparisons

	// read holds the expressions already read.
	read map[nullUseRead]struct{}
}

// nullUseRead names one expression and how it was read.
type nullUseRead struct {
	// expression is the expression.
	expression ast.Expression

	// condition reports whether the expression decided which rows a clause keeps.
	condition bool
}

// permits decides whether a compared parameter may be NULL. The nullability of the
// columns it is compared with stands unless every expression that reads the parameter
// makes NULL pointless.
//
// Takes nullable (bool) which reports whether a column it is compared with is nullable.
// Takes uncast (bool) which reports whether a use of the parameter has no cast.
//
// Returns bool which is true when the comparisons let the parameter be NULL.
func (use nullUse) permits(nullable, uncast bool) bool {
	if use&nullMatchesCast != 0 || use&nullMatches != 0 && uncast {
		return true
	}
	return nullable && use != nullPointless
}

// deferNullability keeps the nullability a comparison gives a parameter until every use
// is known.
//
// Takes raw (ast.RawParameterReference) which is the use.
// Takes nullable (bool) which is the nullability the use gives.
//
// Returns bool which is true when the use lets the parameter be NULL whatever the others
// do.
func (r *TypeResolver) deferNullability(raw ast.RawParameterReference, nullable bool) bool {
	if raw.CastType != nil {
		return nullable
	}
	gathered := &r.params.nullability
	if gathered.uncast == nil {
		gathered.uncast, gathered.columns = make(map[int]bool), make(map[int]bool)
	}
	gathered.uncast[raw.Number] = true
	switch raw.Context {
	case sqlmodel.ParameterContextComparison, sqlmodel.ParameterContextInList, sqlmodel.ParameterContextBetween:
		if nullable {
			gathered.columns[raw.Number] = true
		}
		return false
	default:
		return nullable
	}
}

// settleNullability makes each parameter nullable that its comparisons let be NULL.
//
// Takes parameterTypes (map[int]*sqlmodel.QueryParameter) which holds the parameters by
// number.
func (r *TypeResolver) settleNullability(parameterTypes map[int]*sqlmodel.QueryParameter) {
	gathered := &r.params.nullability
	for number, parameter := range parameterTypes {
		if r.params.compared.nulls[number].permits(gathered.columns[number], gathered.uncast[number]) {
			parameter.Nullable = true
		}
	}
}

// noteAssignedNull makes a parameter the subquery pass typed nullable when a use outside
// the subqueries takes NULL as a value, such as an assignment to a nullable column.
//
// Takes parameter (*sqlmodel.QueryParameter) which is the parameter, or nil.
// Takes raw (ast.RawParameterReference) which is the use.
// Takes scope (*ScopeChain) which is the scope the use's column is read in.
func (r *TypeResolver) noteAssignedNull(ctx context.Context, parameter *sqlmodel.QueryParameter, raw ast.RawParameterReference, scope *ScopeChain) {
	if parameter == nil || raw.Context != sqlmodel.ParameterContextAssignment && raw.Context != sqlmodel.ParameterContextFunctionArgument {
		return
	}
	if _, nullable, err := r.typeFlatParameter(ctx, raw, scope); err == nil && nullable {
		parameter.Nullable = true
	}
}

// noteNullMatches records the parameters a predicate compares, with an operator that
// takes NULL as a value, with something that may be NULL.
//
// Takes expression (ast.Expression) which is the predicate.
// Takes operands ([]ast.Expression) which holds its operands, as predicateOperands lists
// them.
// Takes nullability ([]bool) which holds, parallel to operands, whether each may be NULL.
func (r *TypeResolver) noteNullMatches(expression ast.Expression, operands []ast.Expression, nullability []bool) {
	if r.compared == nil || len(operands) != comparisonOperandCount || !r.takesNull(expression) {
		return
	}
	for index, operand := range operands {
		number, cast, isParameter := comparedParameter(operand, 0)
		if !isParameter || !nullability[comparisonOperandCount-1-index] {
			continue
		}
		if cast {
			r.compared.noteNullUse(number, nullMatchesCast)
		} else {
			r.compared.noteNullUse(number, nullMatches)
		}
	}
}

// takesNull reports whether a predicate takes NULL as a value to compare.
//
// Takes expression (ast.Expression) which is the predicate.
//
// Returns bool which is true for a NULL-safe comparison and a test for NULL.
func (r *TypeResolver) takesNull(expression ast.Expression) bool {
	return ast.RequiredFeature(expression, r.operatorFeatures) == ast.SQLFeatureIsNull
}

// note records what NULL means for each parameter an expression reads.
//
// Takes expression (ast.Expression) which is the expression, or nil.
// Takes condition (bool) which reports whether the expression decides which rows a clause
// keeps, so a NULL result keeps none.
// Takes depth (int) which bounds the walk. Parameters below it count as read elsewhere.
func (w *nullUseWalk) note(expression ast.Expression, condition bool, depth int) {
	if expression == nil || !w.enter(expression, condition) {
		return
	}
	if depth >= MaxExpressionResolveDepth {
		w.noteUnread(expression)
		return
	}
	switch typed := expression.(type) {
	case *ast.ParameterExpression:
		if typed != nil {
			w.collected.noteNullUse(typed.Number, nullMeaningful)
		}
		return
	case *ast.LogicalOpExpression:
	case *ast.UnaryOpExpression:
		condition = condition && typed != nil && typed.Operator == "NOT"
	case *ast.ComparisonExpression, *ast.InListExpression, *ast.BetweenExpression:
		if condition && !w.resolver.takesNull(expression) {
			w.noteCompared(predicateOperands(expression), depth+1)
			return
		}
		condition = false
	default:
		condition = false
	}
	for child := range ast.Children(expression) {
		w.note(child, condition, depth+1)
	}
}

// enter marks an expression as read.
//
// Takes expression (ast.Expression) which is the expression.
// Takes condition (bool) which reports whether it decides which rows a clause keeps.
//
// Returns bool which is false when it was read that way before, or holds no parameter.
func (w *nullUseWalk) enter(expression ast.Expression, condition bool) bool {
	switch expression.(type) {
	case *ast.ColumnRefExpression, *ast.LiteralExpression:
		return false
	case *ast.ParameterExpression:
		return true
	}
	key := nullUseRead{expression: expression, condition: condition}
	if _, isRead := w.read[key]; isRead {
		return false
	}
	if w.read == nil {
		w.read = make(map[nullUseRead]struct{})
	}
	w.read[key] = struct{}{}
	return true
}

// noteUnread records that NULL may have a meaning for every parameter of an expression
// nested too deeply to be read.
//
// Takes expression (ast.Expression) which is the expression.
func (w *nullUseWalk) noteUnread(expression ast.Expression) {
	ast.Walk(expression, func(node ast.Expression) bool {
		if parameter, isParameter := node.(*ast.ParameterExpression); isParameter && parameter != nil {
			w.collected.noteNullUse(parameter.Number, nullMeaningful)
		}
		return true
	})
}

// noteCompared records what NULL means for the parameters in the operands of a comparison
// a NULL operand never satisfies.
//
// Takes operands ([]ast.Expression) which are the operands.
// Takes depth (int) which bounds the walk.
func (w *nullUseWalk) noteCompared(operands []ast.Expression, depth int) {
	for _, operand := range operands {
		if number, _, isParameter := comparedParameter(operand, 0); isParameter {
			w.collected.noteNullUse(number, nullPointless)
			continue
		}
		if row, isRow := operand.(*ast.RowValueExpression); isRow && row != nil && depth < MaxExpressionResolveDepth {
			w.noteCompared(row.Elements, depth+1)
			continue
		}
		w.note(operand, false, depth+1)
	}
}

// comparedParameter returns the parameter an operand is, alone, under a sign, or through
// casts and collations, each of which gives NULL for NULL.
//
// Takes operand (ast.Expression) which is the operand.
// Takes depth (int) which bounds the search.
//
// Returns number (int) which is the parameter's number.
// Returns cast (bool) which reports whether a cast types it.
// Returns found (bool) which is false for any other operand.
func comparedParameter(operand ast.Expression, depth int) (number int, cast, found bool) {
	if depth >= MaxExpressionResolveDepth {
		return 0, false, false
	}
	switch typed := operand.(type) {
	case *ast.ParameterExpression:
		if typed != nil {
			return typed.Number, false, true
		}
	case *ast.CastExpression:
		if typed != nil {
			number, _, found = comparedParameter(typed.Inner, depth+1)
			return number, true, found
		}
	case *ast.CollateExpression:
		if typed != nil {
			return comparedParameter(typed.Inner, depth+1)
		}
	case *ast.UnaryOpExpression:
		number, found = signedParameter(typed)
		return number, false, found
	}
	return 0, false, false
}

// noteNullUse adds one meaning of NULL to what is known of a parameter.
//
// Takes number (int) which is the parameter's number.
// Takes use (nullUse) which is the meaning.
func (into *comparisons) noteNullUse(number int, use nullUse) {
	into.ensureMaps()
	into.nulls[number] |= use
}

// combineNullUses adds what NULL means in more predicates to what is known already.
//
// Takes into (map[int]nullUse) which maps parameter numbers to what is known, or is nil.
// Takes from (map[int]nullUse) which holds what to add.
//
// Returns map[int]nullUse which holds both.
func combineNullUses(into, from map[int]nullUse) map[int]nullUse {
	if into == nil && len(from) > 0 {
		into = make(map[int]nullUse, len(from))
	}
	for number, use := range from {
		into[number] |= use
	}
	return into
}

// noteTableCall records what NULL means for the parameters that comparisons in the
// arguments of a FROM clause's calls read. A parameter passed as an argument itself
// follows the function's own signature.
//
// Takes reference (*ast.RawTableValuedFunctionReference) which holds the calls.
func (w *nullUseWalk) noteTableCall(reference *ast.RawTableValuedFunctionReference) {
	note := func(arguments []ast.Expression) {
		for _, argument := range arguments {
			if named, isNamed := argument.(*ast.NamedArgumentExpression); isNamed && named != nil {
				argument = named.Value
			}
			if _, _, isParameter := comparedParameter(argument, 0); !isParameter {
				w.note(argument, false, 0)
			}
		}
	}
	note(reference.Arguments)
	for index := range reference.Functions {
		note(reference.Functions[index].Arguments)
	}
}
