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

package emitkit

import (
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/sqlmodel"
)

// NameStyle holds the choices the naming plan makes as the style and the type mapping
// say.
type NameStyle struct {
	// NamedTypes reports whether the type mapping maps an enum or a struct type to a named
	// Go type the package declares, so the plan names it. A nil function names none, and
	// every enum and struct keeps the Go type the mapping gives it without a plan.
	NamedTypes func(sqlType sqlmodel.SQLType) bool

	// SQLConstantSuffix ends the name of every SQL constant, as emit.Style holds it.
	SQLConstantSuffix string
}

// nameScope is a set of names taken in one namespace, such as a generated package's
// package-level identifiers, from which each further name is claimed unique. A scope is
// not safe for concurrent use.
type nameScope struct {
	// parent holds immutable reservations shared by sibling scopes.
	parent *nameScope

	// taken holds the names already taken.
	taken map[string]struct{}

	// next maps a name that had to be numbered to the first number not yet tried for it.
	next map[string]int
}

// newNameScope returns a scope in which the given names are already taken.
//
// Takes names (...string) which are the names taken from the start.
//
// Returns *nameScope which is the scope.
func newNameScope(names ...string) *nameScope {
	return newNameScopeWithCapacity(len(names), names...)
}

// newNameScopeWithCapacity reserves room for count names and takes the given names.
//
// Takes count (int) which is the expected number of names in the scope.
// Takes names (...string) which are taken immediately.
//
// Returns *nameScope which holds those names and its own suffix counters.
func newNameScopeWithCapacity(count int, names ...string) *nameScope {
	taken := make(map[string]struct{}, count)
	for _, name := range names {
		taken[name] = struct{}{}
	}
	return &nameScope{taken: taken, next: make(map[string]int), parent: nil}
}

// claim takes a name in the scope in time that stays constant on average however many
// alike names the scope holds. It takes the name itself when it is free, and otherwise
// the first of name2, name3 and so on that is.
//
// Takes name (string) which is the name wanted.
//
// Returns string which is the name taken.
func (s *nameScope) claim(name string) string {
	return goast.ClaimUnique(name, s.next, s.take)
}

// has reports whether a name is already taken in the scope.
//
// Takes name (string) which is the name to check.
//
// Returns bool which is true when the name is taken.
func (s *nameScope) has(name string) bool {
	_, taken := s.taken[name]
	return taken || s.parent != nil && s.parent.has(name)
}

// take marks a name taken as it is, whether or not it already was.
//
// Takes name (string) which is the name to take.
//
// Returns bool which is true when the name was free.
func (s *nameScope) take(name string) bool {
	if s.has(name) {
		return false
	}
	s.taken[name] = struct{}{}
	return true
}

// reservedNames holds the names of the methods' bodies and of the package, which one
// query's planning must avoid besides its own.
type reservedNames struct {
	// PackageLevel is the package-wide scope the query's package-level names are claimed in.
	// A nil scope claims them in a scope of their own.
	PackageLevel *nameScope

	// Methods is the scope of the Queries method set the query's method is claimed in. A nil
	// scope leaves the method its name.
	Methods *nameScope

	// Locals holds the names a method body declares or refers to besides the query's own,
	// which the query's arguments and locals avoid. These are the emitter's locals, and the
	// package-level names any body may refer to, such as helpers, models and named types.
	Locals *nameScope

	// Receiver is the receiver of the Queries methods.
	Receiver string
}

// StyleNames returns the naming choices a style makes, with no named types. These are the
// SQL constants' suffix.
//
// Takes style (*emit.Style) which is the style. StyleNames does not change it.
//
// Returns NameStyle which holds the style's naming choices.
func StyleNames(style *emit.Style) NameStyle {
	return NameStyle{NamedTypes: nil, SQLConstantSuffix: style.SQLConstantSuffix}
}
