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

package mysql

import (
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

const (
	// mySQL9Major is the major version of MySQL 9, which keeps the foreign key a column's
	// REFERENCES clause declares, reserves EXTERNAL and LIBRARY, and has no MD5, SHA or
	// SHA1. MySQL 8.4 ignores the clause, takes the two words as names and has the three
	// functions.
	mySQL9Major = 9
)

// WithServerVersions sets the releases a flavour supports and the one it assumes when
// none is set, in place of MySQL's, for a flavour that numbers its releases its own way,
// such as MariaDB. The MySQL release rules WithServerVersion describes then do not apply.
//
// Takes versions (dialect.ServerVersionRange) which is the flavour's releases.
//
// Returns Option which applies the releases.
func WithServerVersions(versions dialect.ServerVersionRange) Option {
	return func(configured *settings) {
		configured.ServerVersions = versions
		configured.FlavourVersions = true
	}
}

// mySQLRelease returns the MySQL release whose rules a dialect follows.
//
// Takes configured (*settings) which holds the flavour's releases.
// Takes serverVersion (dialect.ServerVersion) which is the resolved release.
//
// Returns dialect.ServerVersion which is the release, or the zero version for a flavour
// that numbers its releases its own way.
func mySQLRelease(configured *settings, serverVersion dialect.ServerVersion) dialect.ServerVersion {
	if configured.FlavourVersions {
		return dialect.ServerVersion{}
	}
	return serverVersion
}

// derivedColumnLists reports whether the server release the engine reads SQL for takes a
// column list after a derived table's alias.
//
// Returns bool which is true from the release WithDerivedColumnListsFrom names.
func (engine *Dialect) derivedColumnLists() bool {
	return engine.serverVersion.Compare(engine.settings.DerivedColumnListsFrom) >= 0
}

// beforeMySQL9 reports whether a release is a MySQL release older than MySQL 9.
//
// Takes release (dialect.ServerVersion) which is the MySQL release, or the zero version
// for a flavour.
//
// Returns bool which is true for MySQL 8.4.
func beforeMySQL9(release dialect.ServerVersion) bool {
	return !release.IsZero() && !release.AtLeast(mySQL9Major, 0)
}

// fromMySQL9 reports whether a release is a MySQL release from MySQL 9 on.
//
// Takes release (dialect.ServerVersion) which is the MySQL release, or the zero version
// for a flavour.
//
// Returns bool which is false for MySQL 8.4 and for a flavour such as MariaDB.
func fromMySQL9(release dialect.ServerVersion) bool {
	return !release.IsZero() && release.AtLeast(mySQL9Major, 0)
}

// mySQLKeywords returns the keywords a MySQL release refuses as an alias and as a name.
//
// Takes release (dialect.ServerVersion) which is the MySQL release, or the zero version
// for MySQL 9's.
//
// Returns dialectkit.AliasKeywords which lists the keywords refused as an alias.
// Returns dialectkit.ReservedNames which lists the keywords refused as a name.
func mySQLKeywords(release dialect.ServerVersion) (dialectkit.AliasKeywords, dialectkit.ReservedNames) {
	if beforeMySQL9(release) {
		return mySQL84AliasKeywords, mySQL84ReservedNames
	}
	return mySQLAliasKeywords, mySQLReservedNames
}

// createGuard parses the guard for an index or view in its flavour and release.
//
// Both families reject a guard combined with OR REPLACE. MySQL added guarded views in 9.1
// and does not support guarded indexes.
//
// Takes kind (statementKind) which is CREATE INDEX or CREATE VIEW.
// Takes release (dialect.ServerVersion) which is zero for an independently numbered
// flavour.
// Takes replaces (bool) which records that this statement requested OR REPLACE.
//
// Returns bool which is true when the valid statement has IF NOT EXISTS.
// Returns error when the guard clause is unsupported or malformed.
func (p *parser) createGuard(kind statementKind, release dialect.ServerVersion, replaces bool) (bool, error) {
	if !p.IsKeyword("IF") {
		return false, nil
	}
	switch {
	case kind == statementKindCreateIndex && !release.IsZero():
		return false, p.syntaxErrorAt("MySQL does not support IF NOT EXISTS on CREATE INDEX")
	case kind == statementKindCreateView && !release.IsZero() && !release.AtLeast(mySQL9Major, 1):
		return false, p.syntaxErrorAt("CREATE VIEW IF NOT EXISTS requires MySQL 9.1 or later")
	case replaces:
		return false, p.syntaxErrorAt("OR REPLACE and IF NOT EXISTS cannot be used together")
	default:
		return p.MatchIfNotExists()
	}
}
