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
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

const (
	// keywordUser is the RBAC object keyword for USER statements.
	keywordUser = "USER"

	// keywordRole is the RBAC object keyword for ROLE statements.
	keywordRole = "ROLE"

	// keywordPolicy is the RBAC object keyword for POLICY statements.
	keywordPolicy = "POLICY"

	// keywordRow is the optional ROW qualifier preceding POLICY.
	keywordRow = "ROW"

	// keywordQuota is the RBAC object keyword for QUOTA statements.
	keywordQuota = "QUOTA"

	// keywordSettings is the SETTINGS qualifier preceding PROFILE.
	keywordSettings = "SETTINGS"

	// keywordProfile is the RBAC object keyword for SETTINGS PROFILE statements.
	keywordProfile = "PROFILE"
)

// parseCreateUser handles `CREATE USER [IF NOT EXISTS | OR REPLACE] name [, ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed CREATE USER mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseCreateUser() (*ast.SchemaChange, error) {
	return p.parseRBACCreate(keywordUser, &ast.CreateUser{})
}

// parseCreateRole handles `CREATE ROLE [IF NOT EXISTS | OR REPLACE] name [, ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed CREATE ROLE mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseCreateRole() (*ast.SchemaChange, error) {
	return p.parseRBACCreate(keywordRole, &ast.CreateRole{})
}

// parseCreatePolicy handles `CREATE [ROW] POLICY [IF NOT EXISTS | OR REPLACE] name [,
// ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed CREATE POLICY mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseCreatePolicy() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCreate); err != nil {
		return nil, err
	}
	p.skipCreatePrefixesInParser()
	p.MatchKeyword(keywordRow)
	return p.captureRBACPolicyOrProfile(keywordPolicy, &ast.CreatePolicy{}, true)
}

// parseCreateQuota handles `CREATE QUOTA [IF NOT EXISTS | OR REPLACE] name [, ...]
// [...]`.
//
// Returns *ast.SchemaChange which is the parsed CREATE QUOTA mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseCreateQuota() (*ast.SchemaChange, error) {
	return p.parseRBACCreate(keywordQuota, &ast.CreateQuota{})
}

// parseCreateSettingsProfile handles `CREATE SETTINGS PROFILE [IF NOT EXISTS | OR
// REPLACE] name [, ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed CREATE SETTINGS PROFILE mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseCreateSettingsProfile() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCreate); err != nil {
		return nil, err
	}
	p.skipCreatePrefixesInParser()
	p.MatchKeyword(keywordSettings)
	return p.captureRBACPolicyOrProfile(keywordProfile, &ast.CreateSettingsProfile{}, true)
}

// captureRBACPolicyOrProfile consolidates the parse-name-and-body step shared by the
// POLICY and PROFILE variants of CREATE, ALTER, and DROP.
//
// When isCreate is true the modifier branch matches MatchIfNotExists (CREATE). Otherwise
// it matches MatchIfExists (ALTER and DROP).
//
// Takes objectKeyword (string) which is the trailing object word (POLICY or PROFILE).
// Takes operation (ast.AccessOperation) which receives the parsed access clause.
// Takes isCreate (bool) which selects the CREATE rather than the ALTER/DROP modifier
// shape.
//
// Returns *ast.SchemaChange which is the parsed mutation.
// Returns error when the object keyword is missing or the name cannot be parsed.
func (p *parser) captureRBACPolicyOrProfile(objectKeyword string, operation ast.AccessOperation, isCreate bool) (*ast.SchemaChange, error) {
	if !p.MatchKeyword(objectKeyword) {
		return nil, dialectkit.NewParseError(p.Current(), "expected "+objectKeyword)
	}
	ifExists := false
	var err error
	if isCreate {
		err = p.matchRBACCreateModifiers()
	} else {
		ifExists, err = p.MatchIfExists()
	}
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	*operation.AccessObject() = ast.AccessClause{Name: name, IfExists: ifExists, Body: p.consumeRemainderAsText(), Cluster: ""}
	return ast.NewSchemaChange(operation), nil
}

// matchRBACCreateModifiers consumes the optional create modifier that ClickHouse RBAC
// statements place after the object keyword, as in `CREATE USER [IF NOT EXISTS | OR
// REPLACE] name`.
//
// The pre-keyword skipCreatePrefixesInParser only covers the `CREATE OR REPLACE TABLE`
// shape used by tables and views. For RBAC the modifier follows the keyword, so without
// this consume `OR REPLACE` would be misread as the object name. Only one of the two
// modifiers is legal, so a single branch suffices.
//
// Returns error when OR is not followed by REPLACE, or IF by NOT EXISTS.
func (p *parser) matchRBACCreateModifiers() error {
	if p.MatchKeyword("OR") {
		_, err := p.ExpectKeyword("REPLACE")
		return err
	}
	_, err := p.MatchIfNotExists()
	return err
}

// parseRBACCreate is the shared body of the RBAC CREATE handlers (USER, ROLE, QUOTA).
//
// Takes objectKeyword (string) which is the object word to match after CREATE.
// Takes operation (ast.AccessOperation) which receives the parsed access clause.
//
// Returns *ast.SchemaChange which is the parsed CREATE mutation.
// Returns error when the object keyword is missing or the name cannot be parsed.
func (p *parser) parseRBACCreate(objectKeyword string, operation ast.AccessOperation) (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordCreate); err != nil {
		return nil, err
	}
	p.skipCreatePrefixesInParser()
	if !p.MatchKeyword(objectKeyword) {
		return nil, dialectkit.NewParseError(p.Current(), "expected "+objectKeyword)
	}
	if err := p.matchRBACCreateModifiers(); err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	*operation.AccessObject() = ast.AccessClause{Name: name, Body: p.consumeRemainderAsText(), Cluster: "", IfExists: false}
	return ast.NewSchemaChange(operation), nil
}

// parseAlterUser handles `ALTER USER [IF EXISTS] name [, ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed ALTER USER mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseAlterUser() (*ast.SchemaChange, error) {
	return p.parseRBACAlter(keywordUser, &ast.AlterUser{})
}

// parseAlterRole handles `ALTER ROLE [IF EXISTS] name [, ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed ALTER ROLE mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseAlterRole() (*ast.SchemaChange, error) {
	return p.parseRBACAlter(keywordRole, &ast.AlterRole{})
}

// parseAlterPolicy handles `ALTER [ROW] POLICY [IF EXISTS] name [, ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed ALTER POLICY mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseAlterPolicy() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("ALTER"); err != nil {
		return nil, err
	}
	p.MatchKeyword(keywordRow)
	return p.captureRBACPolicyOrProfile(keywordPolicy, &ast.AlterPolicy{}, false)
}

// parseAlterQuota handles `ALTER QUOTA [IF EXISTS] name [, ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed ALTER QUOTA mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseAlterQuota() (*ast.SchemaChange, error) {
	return p.parseRBACAlter(keywordQuota, &ast.AlterQuota{})
}

// parseAlterSettingsProfile handles `ALTER SETTINGS PROFILE [IF EXISTS] name [, ...]
// [...]`.
//
// Returns *ast.SchemaChange which is the parsed ALTER SETTINGS PROFILE mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseAlterSettingsProfile() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("ALTER"); err != nil {
		return nil, err
	}
	p.MatchKeyword(keywordSettings)
	return p.captureRBACPolicyOrProfile(keywordProfile, &ast.AlterSettingsProfile{}, false)
}

// parseRBACAlter is the shared body of the RBAC ALTER handlers (USER, ROLE, QUOTA).
//
// Takes objectKeyword (string) which is the object word to match after ALTER.
// Takes operation (ast.AccessOperation) which receives the parsed access clause.
//
// Returns *ast.SchemaChange which is the parsed ALTER mutation.
// Returns error when the object keyword is missing or the name cannot be parsed.
func (p *parser) parseRBACAlter(objectKeyword string, operation ast.AccessOperation) (*ast.SchemaChange, error) {
	return p.parseRBACAlterOrDrop("ALTER", objectKeyword, operation)
}

// parseDropUser handles `DROP USER [IF EXISTS] name [, ...] [ON CLUSTER c]`.
//
// Returns *ast.SchemaChange which is the parsed DROP USER mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseDropUser() (*ast.SchemaChange, error) {
	return p.parseRBACDrop(keywordUser, &ast.DropUser{})
}

// parseDropRole handles `DROP ROLE [IF EXISTS] name [, ...] [ON CLUSTER c]`.
//
// Returns *ast.SchemaChange which is the parsed DROP ROLE mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseDropRole() (*ast.SchemaChange, error) {
	return p.parseRBACDrop(keywordRole, &ast.DropRole{})
}

// parseDropPolicy handles `DROP [ROW] POLICY [IF EXISTS] name [, ...] [...]`.
//
// Returns *ast.SchemaChange which is the parsed DROP POLICY mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseDropPolicy() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordDrop); err != nil {
		return nil, err
	}
	p.MatchKeyword(keywordRow)
	return p.captureRBACPolicyOrProfile(keywordPolicy, &ast.DropPolicy{}, false)
}

// parseDropQuota handles `DROP QUOTA [IF EXISTS] name [, ...] [ON CLUSTER c]`.
//
// Returns *ast.SchemaChange which is the parsed DROP QUOTA mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseDropQuota() (*ast.SchemaChange, error) {
	return p.parseRBACDrop(keywordQuota, &ast.DropQuota{})
}

// parseDropSettingsProfile handles `DROP SETTINGS PROFILE [IF EXISTS] name [, ...]
// [...]`.
//
// Returns *ast.SchemaChange which is the parsed DROP SETTINGS PROFILE mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseDropSettingsProfile() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(keywordDrop); err != nil {
		return nil, err
	}
	p.MatchKeyword(keywordSettings)
	return p.captureRBACPolicyOrProfile(keywordProfile, &ast.DropSettingsProfile{}, false)
}

// parseRBACDrop is the shared body of the RBAC DROP handlers (USER, ROLE, QUOTA).
//
// Takes objectKeyword (string) which is the object word to match after DROP.
// Takes operation (ast.AccessOperation) which receives the parsed access clause.
//
// Returns *ast.SchemaChange which is the parsed DROP mutation.
// Returns error when the object keyword is missing or the name cannot be parsed.
func (p *parser) parseRBACDrop(objectKeyword string, operation ast.AccessOperation) (*ast.SchemaChange, error) {
	return p.parseRBACAlterOrDrop(keywordDrop, objectKeyword, operation)
}

// parseRBACAlterOrDrop consolidates the ALTER and DROP RBAC paths.
//
// Both forms use MatchIfExists. An optional `ON CLUSTER <name>` clause is captured under
// engineClauseOnCluster before the remainder of the statement is consumed so the cluster
// qualifier is preserved separately from the trailing statement body.
//
// Takes verb (string) which is the leading keyword (ALTER or DROP).
// Takes objectKeyword (string) which is the object word to match after the verb.
// Takes operation (ast.AccessOperation) which receives the parsed access clause.
//
// Returns *ast.SchemaChange which is the parsed mutation.
// Returns error when the object keyword is missing or the name cannot be parsed.
func (p *parser) parseRBACAlterOrDrop(verb, objectKeyword string, operation ast.AccessOperation) (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword(verb); err != nil {
		return nil, err
	}
	if !p.MatchKeyword(objectKeyword) {
		return nil, dialectkit.NewParseError(p.Current(), "expected "+objectKeyword)
	}
	ifExists, err := p.MatchIfExists()
	if err != nil {
		return nil, err
	}
	name, err := p.parseIdentifierOrKeyword()
	if err != nil {
		return nil, err
	}
	*operation.AccessObject() = ast.AccessClause{
		Name:     name,
		Cluster:  p.matchOnCluster(),
		IfExists: ifExists,
		Body:     p.consumeRemainderAsText(),
	}
	return ast.NewSchemaChange(operation), nil
}

// parseGrant handles `GRANT priv [, ...] ON target TO principal [, ...] [WITH GRANT
// OPTION]`.
//
// Returns *ast.SchemaChange which is the parsed GRANT mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseGrant() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("GRANT"); err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.Grant{Body: p.consumeRemainderAsText()}), nil
}

// parseRevoke handles `REVOKE priv [, ...] ON target FROM principal [, ...]`.
//
// Returns *ast.SchemaChange which is the parsed REVOKE mutation.
// Returns error when the statement cannot be parsed.
func (p *parser) parseRevoke() (*ast.SchemaChange, error) {
	if _, err := p.ExpectKeyword("REVOKE"); err != nil {
		return nil, err
	}
	return ast.NewSchemaChange(&ast.Revoke{Body: p.consumeRemainderAsText()}), nil
}
