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
	"slices"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/resolve"
	"seagull.sh/seagull/internal/sqlmodel"
)

// errAmbiguousRoutine marks a DROP whose name identifies multiple visible signatures.
var errAmbiguousRoutine = errors.New("the routine name is ambiguous")

// dropRoutine removes the single visible overload named by DROP FUNCTION or PROCEDURE.
//
// Takes drop (*ast.DropFunction) which identifies the routine and any argument types
// specified in the DROP.
//
// Returns error which reports an ambiguous target or an unguarded missing target.
func (b *catalogueBuilder) dropRoutine(drop *ast.DropFunction) error {
	owner, found, err := b.findDropRoutine(drop)
	if err != nil {
		return err
	}
	if found == nil {
		return missingDropTarget(drop.IfExists, "%s %s not found in schema %s", routineNoun(drop.Routine), drop.Name.Name, b.searchedSchemas(drop.Name.Schema))
	}
	key := b.key(drop.Name.Name)
	functions := slices.DeleteFunc(slices.Clone(owner.Functions[key]), func(f *sqlmodel.Function) bool { return f == found })
	if len(functions) == 0 {
		delete(owner.Functions, key)
	} else {
		owner.Functions[key] = functions
	}
	delete(b.procedureInputs, found)
	return nil
}

// findDropRoutine selects the visible overload, refusing ambiguous routine names.
//
// Takes drop (*ast.DropFunction) which identifies the routine and any argument types
// specified in the DROP.
//
// Returns *sqlmodel.Schema which owns the overload, or is nil when absent.
// Returns *sqlmodel.Function which identifies the matching overload, or is nil when
// absent.
// Returns error which reports an ambiguous name.
func (b *catalogueBuilder) findDropRoutine(drop *ast.DropFunction) (*sqlmodel.Schema, *sqlmodel.Function, error) {
	var found *sqlmodel.Function
	var owner *sqlmodel.Schema
	for schema, functions := range b.catalogue.FunctionsOnPath(drop.Name.Schema, drop.Name.Name) {
		for _, candidate := range functions {
			switch {
			case !b.routineMatches(drop, candidate):
				continue
			case found == nil:
				owner, found = schema, candidate
			case !resolve.ArgumentTypesMatch(b.routineIdentity(found), b.routineIdentity(candidate)):
				return nil, nil, refused(errAmbiguousRoutine, "%s name %q is not unique", routineNoun(drop.Routine), drop.Name.Name)
			}
		}
		if found != nil && (drop.FirstSchema || drop.Arguments != nil) {
			break
		}
	}
	return owner, found, nil
}

// routineMatches reports whether this routine has the kind and signature DROP names.
//
// Takes drop (*ast.DropFunction) which identifies the routine and any argument types
// specified in the DROP.
// Takes candidate (*sqlmodel.Function) which describes the visible overload to check.
//
// Returns bool which reports whether the overload matches the DROP statement.
func (b *catalogueBuilder) routineMatches(drop *ast.DropFunction, candidate *sqlmodel.Function) bool {
	if candidate == nil || !b.sameName(candidate.Name, drop.Name.Name) || candidate.IsProcedure != (drop.Routine == ast.RoutineProcedure) {
		return false
	}
	if drop.Arguments == nil || resolve.ArgumentTypesMatch(b.routineIdentity(candidate), drop.Arguments) {
		return true
	}
	return drop.AllowOutputTypes && resolve.ArgumentTypesMatch(candidate.Arguments, drop.Arguments)
}

// routineIdentity returns the input slots that identify the routine.
//
// Takes function (*sqlmodel.Function) which identifies the routine in the catalogue.
//
// Returns []sqlmodel.FunctionArgument which lists the arguments used to distinguish
// overloads.
func (b *catalogueBuilder) routineIdentity(function *sqlmodel.Function) []sqlmodel.FunctionArgument {
	if inputs, ok := b.procedureInputs[function]; ok {
		return inputs
	}
	return function.Arguments
}

// routineNoun names the SQL object of a signature-bearing DROP.
//
// Takes kind (ast.RoutineKind) which distinguishes a procedure from a function.
//
// Returns string which is the SQL noun for the routine kind.
func routineNoun(kind ast.RoutineKind) string {
	if kind == ast.RoutineProcedure {
		return "procedure"
	}
	return "function"
}

// rememberProcedureInputs retains the identity of an installed procedure independently of
// the OUT slots its CALL signature accepts.
//
// Takes function (*sqlmodel.Function) which identifies the routine in the catalogue.
// Takes inputs ([]sqlmodel.FunctionArgument) which lists the procedure's input arguments.
func (b *catalogueBuilder) rememberProcedureInputs(function *sqlmodel.Function, inputs []sqlmodel.FunctionArgument) {
	if inputs == nil {
		return
	}
	if b.procedureInputs == nil {
		b.procedureInputs = make(map[*sqlmodel.Function][]sqlmodel.FunctionArgument)
	}
	args := slices.Clone(inputs)
	for i := range args {
		args[i].Type = b.resolveNestedTypeName(args[i].Type, 0)
	}
	b.procedureInputs[function] = args
}
