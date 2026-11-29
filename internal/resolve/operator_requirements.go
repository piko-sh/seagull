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
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// noteOperatorRequirement keeps a notice for an operator the engine lacks between the
// types of its operands, for the select list to report.
//
// Takes expression (*ast.BinaryOpExpression) which is the operation.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
func (r *TypeResolver) noteOperatorRequirement(expression *ast.BinaryOpExpression, left, right sqlmodel.SQLType) {
	problem := r.operatorProblem(expression.Operator, left, right)
	if problem != nil {
		r.notices.add(problem)
	}
	if r.item != nil && r.query.Expressions != nil {
		use := r.use(expression)
		result := r.query.Expressions[use]
		result.OperatorProblem = problem
		r.query.Expressions[use] = result
	}
}

// operatorProblem asks the dialect what the engine needs to have an operator between two
// types and checks the schema has it. An operator the engine lacks, or one whose
// extension the schema does not hold, is a Q005 warning, as an unknown function is.
//
// Takes operator (string) which is the operator.
// Takes left (sqlmodel.SQLType) which is the left operand's type.
// Takes right (sqlmodel.SQLType) which is the right operand's type.
//
// Returns *Error which is the warning, or nil when the engine has the operator.
func (r *TypeResolver) operatorProblem(operator string, left, right sqlmodel.SQLType) *Error {
	port := r.capabilities.OperatorRequirements
	if port == nil || !port.RequiresOperands(operator) {
		return nil
	}
	requirement := port.OperatorRequirement(operator, left, right)
	signature := operator + "(" + operandTypeName(left) + ", " + operandTypeName(right) + ")"
	switch {
	case requirement.Missing:
		return newError(diag.CodeUnknownFunction, "the engine has no operator %s between %s and %s",
			operator, operandTypeName(left), operandTypeName(right)).about(diag.SubjectOperator, signature)
	case requirement.Extension != "" && !r.holdsExtension(requirement.Extension):
		return newError(diag.CodeUnknownFunction,
			"operator %s between %s and %s needs the %s extension, which no migration creates; add CREATE EXTENSION IF NOT EXISTS %s to a migration",
			operator, operandTypeName(left), operandTypeName(right), requirement.Extension, requirement.Extension).
			about(diag.SubjectOperator, signature)
	default:
		return nil
	}
}

// holdsExtension reports whether the schema the query runs against has an extension
// installed, comparing names regardless of letter case.
//
// Takes name (string) which is the extension's name.
//
// Returns bool which is true when the schema holds the extension, or when there is no
// schema to ask.
func (r *TypeResolver) holdsExtension(name string) bool {
	if r.catalogue == nil {
		return true
	}
	for installed := range r.catalogue.Extensions {
		if strings.EqualFold(installed, name) {
			return true
		}
	}
	return false
}

// operandTypeName gives the operand's engine type name or the fallback name for an
// unknown type.
//
// Takes sqlType (sqlmodel.SQLType) which is the operand's type.
//
// Returns string which is the name.
func operandTypeName(sqlType sqlmodel.SQLType) string {
	if sqlType.EngineName == "" {
		return "unknown"
	}
	return sqlType.EngineName
}
