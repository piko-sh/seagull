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

package postgres

import (
	"slices"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/postgres/pgext"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

// WithoutBuiltinFunctions removes all overloads of the named built-in functions.
//
// Names match without regard to case, and repeated calls accumulate. Extra functions are
// registered afterwards, allowing replacement signatures.
//
// Takes names (...string) which name the built-in functions to leave out.
//
// Returns Option which leaves them out.
func WithoutBuiltinFunctions(names ...string) Option {
	return func(configured *settings) {
		for _, name := range names {
			configured.WithheldFunctions = append(configured.WithheldFunctions, strings.ToLower(name))
		}
	}
}

// WithStatementExtensions registers statement extensions that recognise and parse SQL
// beyond the built-in grammar, including specialised forms of built-in statement kinds.
//
// Extensions are appended in declaration order and consulted in that order. The first
// that claims a statement parses it. An extension that returns a kind below
// pgext.StatementKindExtensionBase is ignored. A valid claim overrides the built-in
// classification, as needed for forms such as SELECT create_hypertable(...).
//
// Takes extensions (...pgext.StatementExtensionPort) which are appended in declaration
// order. A nil extension is left out.
//
// Returns Option which adds the extensions.
func WithStatementExtensions(extensions ...pgext.StatementExtensionPort) Option {
	return func(configured *settings) {
		for _, extension := range extensions {
			if extension != nil {
				configured.SerialQueryHooks = true
				configured.StatementExtensions = append(configured.StatementExtensions, extension)
			}
		}
	}
}

// WithPostParseHook registers a hook that runs after successful DDL dispatch, including
// extension handlers and statements with no handler. Hooks run in declaration order.
//
// Takes hook (pgext.PostParseHook) which runs after each built-in DDL handler.
//
// Returns Option which adds the hook.
func WithPostParseHook(hook pgext.PostParseHook) Option {
	return func(configured *settings) {
		if hook != nil {
			configured.PostParseHooks = append(configured.PostParseHooks, hook)
		}
	}
}

// WithInsertKeywords registers additional words that begin INSERT-like statements.
//
// This supports dialect forms such as CockroachDB's UPSERT. Registrations accumulate.
// These statements do not accept ON CONFLICT, and their analysis records that they
// replace a conflicting row, as ON CONFLICT DO UPDATE does.
//
// Takes keywords (...string) which are the words, matched without regard to case.
//
// Returns Option which adds the words.
func WithInsertKeywords(keywords ...string) Option {
	return func(configured *settings) {
		for _, keyword := range keywords {
			if keyword != "" {
				configured.InsertKeywords = append(configured.InsertKeywords, strings.ToUpper(keyword))
			}
		}
	}
}

// WithRowValueTypeHook adds a hook for typing a relation used as a value.
//
// The newest hook is tried first. A nil result falls through to earlier hooks and then
// PostgreSQL's default behaviour.
//
// Takes hook (func(relation dialect.RowRelation) *sqlmodel.SQLType) which returns the
// row's type, or nil to leave the relation to the earlier hooks and the built-in rule.
//
// Returns Option which adds the hook.
func WithRowValueTypeHook(hook func(relation dialect.RowRelation) *sqlmodel.SQLType) Option {
	return func(configured *settings) {
		if hook != nil {
			configured.SerialQueryHooks = true
			configured.RowValueTypeHooks = append(configured.RowValueTypeHooks, hook)
		}
	}
}

// WithAccessorArrows types value -> accessor as the equivalent accessor-function call,
// selecting an overload from the value type. The result is unknown when no overload
// matches or matching return types disagree, and JSON arrows keep their usual meaning.
//
// Takes accessorTypes (...string) which name the accessor types, as the dialect's type
// table spells them. A later call adds to them.
//
// Returns Option which sets the rule.
func WithAccessorArrows(accessorTypes ...string) Option {
	return func(configured *settings) {
		configured.AccessorTypes = append(configured.AccessorTypes, accessorTypes...)
	}
}

// WithReservedNames sets the keywords the engine refuses, unquoted, as a column's and a
// table's name in a definition, in place of PostgreSQL's.
//
// Takes columns (string) which lists, separated by spaces, the keywords refused as a
// column's name.
// Takes tables (string) which lists the keywords refused as a table's name.
//
// Returns Option which applies the lists.
func WithReservedNames(columns, tables string) Option {
	return func(configured *settings) {
		configured.ReservedColumns = columns
		configured.ReservedTables = tables
	}
}

// WithBareAliasRefusals sets the keywords the engine refuses, unquoted, as an alias
// written straight after a select item, in place of PostgreSQL's.
//
// Takes words (string) which lists the keywords, separated by spaces.
//
// Returns Option which applies the list.
func WithBareAliasRefusals(words string) Option {
	return func(configured *settings) {
		configured.BareAliasRefusals = words
	}
}

// WithSchemaRules names the constraints and indexes a migration leaves unnamed as a
// flavour does, such as CockroachDB, where PostgreSQL's naming does not apply.
//
// Takes rules (dialect.SchemaRules) which is the flavour's naming.
//
// Returns Option which applies the naming.
func WithSchemaRules(rules dialect.SchemaRules) Option {
	return func(configured *settings) {
		configured.SchemaRules = rules
	}
}

// WithDDLRules changes how the dialect says its engine applies DDL, starting from
// PostgreSQL's rules.
//
// Takes change (func(*dialect.DDLRules)) which sets the flavour's rules.
//
// Returns Option which applies the change.
func WithDDLRules(change func(*dialect.DDLRules)) Option {
	return func(configured *settings) {
		change(&configured.DDL)
	}
}

// WithVersionedDDLRules supplies a flavour's release-specific DDL facts. The release is
// resolved after every option is applied.
//
// Takes change (func(*dialect.DDLRules, dialect.ServerVersion)) which adjusts the rules
// for the resolved release.
//
// Returns Option which applies it.
func WithVersionedDDLRules(change func(*dialect.DDLRules, dialect.ServerVersion)) Option {
	return func(configured *settings) { configured.ddlForVersion = change }
}

// WithOrdering sets where the engine sorts NULL and how it writes a NULL placement, for a
// flavour that sorts NULL as the smallest value, as CockroachDB does, where PostgreSQL
// sorts it as the largest.
//
// Takes ordering (dialect.OrderingSyntax) which describes the engine's NULL ordering.
//
// Returns Option which applies it.
func WithOrdering(ordering dialect.OrderingSyntax) Option {
	return func(configured *settings) {
		configured.Ordering = ordering
	}
}

// WithSystemColumns sets the columns the engine gives every table without the table
// declaring them, for a flavour that lacks some of PostgreSQL's, as CockroachDB lacks
// xmin and ctid.
//
// Takes names (...string) which are the columns, replacing PostgreSQL's.
//
// Returns Option which applies them.
func WithSystemColumns(names ...string) Option {
	return func(configured *settings) {
		configured.SystemColumns = slices.Clone(names)
	}
}

// WithSearchPath sets the initial schema search order, defaulting to public. Migrations
// create unqualified objects in the first existing schema, and generated names omit
// schemas on the path.
//
// Names follow unquoted identifier rules. "$user" is omitted, and migrations may later
// change the path.
//
// Takes schemas (...string) which are the schemas, in order. An empty list keeps the
// default.
//
// Returns Option which applies the search path.
func WithSearchPath(schemas ...string) Option {
	return func(configured *settings) {
		configured.SearchPath = slices.DeleteFunc(slices.Clone(schemas), func(schema string) bool {
			return schema == currentUserSchema || schema == ""
		})
	}
}

// WithLexicalRules replaces the rules used for statement splitting, comment skipping and
// dialect information.
//
// The statement tokeniser still expects PostgreSQL quoting.
//
// Takes rules (sqllex.Rules) which are the flavour's lexical rules, such as those its own
// lexical package returns.
//
// Returns Option which applies the rules to the dialect.
func WithLexicalRules(rules sqllex.Rules) Option {
	return func(configured *settings) {
		configured.LexicalRules = rules
	}
}

// WithServerVersions sets the releases a flavour supports and the one it assumes when
// none is set, in place of PostgreSQL's, for a flavour that numbers its releases its own
// way, such as CockroachDB.
//
// Takes versions (dialect.ServerVersionRange) which is the flavour's releases.
//
// Returns Option which applies the releases.
func WithServerVersions(versions dialect.ServerVersionRange) Option {
	return func(configured *settings) {
		configured.ServerVersions = versions
	}
}
