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
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Common holds the settings shared by all grammars.
//
// Functions register in order. Hooks run newest first until one supplies an answer.
type Common[B any] struct {
	// ExtraTypes maps folded names to extension types.
	ExtraTypes map[string]sqlmodel.SQLType

	// Name is the identifier reported by Info.
	Name string

	// ServerVersion is the requested server release. Empty selects the dialect default.
	ServerVersion string

	// ExtraFunctions registers built-ins after the dialect has populated its catalogue.
	ExtraFunctions []func(B)

	// TypeNormaliserHooks resolve a written type spelling before its component names.
	TypeNormaliserHooks NormaliserHooks

	// ImplicitCastHooks decide whether a conversion is implicit.
	ImplicitCastHooks []func(from, to sqlmodel.SQLType) *bool

	// PromoteTypeHooks choose the common result type of a pair of operands.
	PromoteTypeHooks []func(left, right sqlmodel.SQLType) *sqlmodel.SQLType

	// Limits bounds the depth and token count of a statement.
	Limits Limits

	// ServerVersions is the engine's release policy before any display name override.
	ServerVersions dialect.ServerVersionRange

	// SerialQueryHooks preserves registration-owned mutable state while analysing queries.
	SerialQueryHooks bool
}

// CommonSettings returns the embedded block configured by CommonOptions.
//
// Returns *Common[B] which belongs to one engine's configuration.
func (c *Common[B]) CommonSettings() *Common[B] { return c }

// CommonOptions supplies typed option constructors to an engine embedding Common.
//
// S is the settings pointer, B the function catalogue builder and O the engine option.
type CommonOptions[S interface{ CommonSettings() *Common[B] }, B any, O ~func(S)] struct{}

// BuiltinQueryHooks closes the installation of a flavour's read-only hooks. Options
// supplied by the caller follow it and retain the ordinary sequential hook contract.
//
// Returns O which enables concurrent analysis for the installed hooks.
func (CommonOptions[S, B, O]) BuiltinQueryHooks() O {
	return func(s S) { s.CommonSettings().SerialQueryHooks = false }
}

// WithName sets the name Info reports.
//
// Takes name (string) which identifies the dialect.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithName(name string) O {
	return func(s S) {
		configured := s.CommonSettings()
		configured.Name = name
	}
}

// WithServerVersion sets the requested server release.
//
// Takes version (string) which is a release or empty to assume the dialect default.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithServerVersion(version string) O {
	return func(s S) {
		configured := s.CommonSettings()
		configured.ServerVersion = version
	}
}

// WithExtraTypes registers types under lower-case names.
//
// Later calls win. Within each call, original keys apply in lexical order.
//
// Takes types (map[string]sqlmodel.SQLType) which holds extension types.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithExtraTypes(types map[string]sqlmodel.SQLType) O {
	return func(s S) {
		configured := s.CommonSettings()
		if configured.ExtraTypes == nil {
			configured.ExtraTypes = make(map[string]sqlmodel.SQLType, len(types))
		}
		for _, name := range slices.Sorted(maps.Keys(types)) {
			configured.ExtraTypes[strings.ToLower(name)] = types[name]
		}
	}
}

// WithExtraFunctions adds a function catalogue registration.
//
// Takes register (func(B)) which adds functions after the native catalogue is built.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithExtraFunctions(register func(B)) O {
	return func(s S) {
		configured := s.CommonSettings()
		if register != nil {
			configured.ExtraFunctions = append(configured.ExtraFunctions, register)
		}
	}
}

// WithTypeNormaliserHook adds a type normaliser. The newest hook that answers wins.
//
// Takes hook (func(string, []int) *sqlmodel.SQLType) which may decline with nil.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithTypeNormaliserHook(hook func(string, []int) *sqlmodel.SQLType) O {
	return func(s S) {
		configured := s.CommonSettings()
		if hook != nil {
			configured.SerialQueryHooks = true
			configured.TypeNormaliserHooks = append(configured.TypeNormaliserHooks, hook)
		}
	}
}

// WithImplicitCastHook adds a rule that decides whether a conversion is implicit.
//
// Takes hook (func(from, to sqlmodel.SQLType) *bool) which may decline with nil.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithImplicitCastHook(hook func(from, to sqlmodel.SQLType) *bool) O {
	return func(s S) {
		configured := s.CommonSettings()
		if hook != nil {
			configured.SerialQueryHooks = true
			configured.ImplicitCastHooks = append(configured.ImplicitCastHooks, hook)
		}
	}
}

// WithPromoteTypeHook adds a rule for promoting two types to a common result.
//
// Takes hook (func(left, right sqlmodel.SQLType) *sqlmodel.SQLType) which may decline
// with nil.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithPromoteTypeHook(hook func(left, right sqlmodel.SQLType) *sqlmodel.SQLType) O {
	return func(s S) {
		configured := s.CommonSettings()
		if hook != nil {
			configured.SerialQueryHooks = true
			configured.PromoteTypeHooks = append(configured.PromoteTypeHooks, hook)
		}
	}
}

// WithMaxParseDepth sets a limit on recursive statement parsing.
//
// Takes depth (int) which selects the parser depth as Limits.WithMaxParseDepth describes.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithMaxParseDepth(depth int) O {
	return func(s S) {
		configured := s.CommonSettings()
		configured.Limits = configured.Limits.WithMaxParseDepth(depth)
	}
}

// WithMaxTokensPerStatement sets a limit on the tokens a statement can consume.
//
// Takes limit (int) which selects the budget as Limits.WithMaxTokensPerStatement
// describes.
//
// Returns O which applies the setting.
func (CommonOptions[S, B, O]) WithMaxTokensPerStatement(limit int) O {
	return func(s S) {
		configured := s.CommonSettings()
		configured.Limits = configured.Limits.WithMaxTokensPerStatement(limit)
	}
}
