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

package dialecttest

import "testing"

// engineFactProbe is one live check of a dialect's Info against an engine.
type engineFactProbe struct {
	// run checks the fields against the fixture's engine.
	run func(t *testing.T, fixture *EngineFixture)

	// name names the subtest the probe runs as.
	name string

	// fields lists the Info fields the probe observes, a DDLRules field as DDL.Name.
	fields []string
}

// engineFactProbes lists every live probe in the order RunEngineFacts runs them. The
// probe that adds a column to the fixture's table comes last.
var engineFactProbes = []engineFactProbe{
	{name: "EmptyListTestsMatchNoRowAndEveryRow", fields: []string{"Lists"}, run: checkEmptyLists},
	{name: "ArrayFormsTestMembership", fields: []string{"Lists"}, run: checkArrayForms},
	{name: "JSONFormsTestMembership", fields: []string{"Lists"}, run: checkJSONForms},
	{name: "PaginationLimitsAndSkipsRows", fields: []string{"Pagination"}, run: checkPagination},
	{name: "CastsConvertToEveryListedType", fields: []string{"Filters"}, run: checkCasts},
	{name: "UngroupedColumnsFollowTheEngine", fields: []string{"UngroupedColumns"}, run: checkUngroupedColumns},
	{name: "SelectAliasOperandsAreAcceptedByTheEngine", fields: []string{"SelectAliasOperands"}, run: checkSelectAliasOperands},
	{name: "RuntimeBuilderTemplatesKeepTheRowsOfTheirQueries", fields: []string{"Pagination"}, run: checkBuilderTemplates},
	{name: "IdentifiersMatchAsTheInfoSays", fields: []string{"IdentifierQuote", "Identifiers"}, run: checkIdentifiers},
	{name: "CommentsAndPlaceholdersRunOnTheEngine", fields: []string{"Comments", "Placeholders"}, run: checkCommentsAndPlaceholders},
	{name: "ConversionTypesAndFunctionsExist", fields: []string{"TextType", "ToJSON", "FloatBits", "Filters"}, run: checkConversions},
	{name: "ImplicitColumnsAreReadable", fields: []string{"RowIDAliases", "SystemColumns"}, run: checkImplicitColumns},
	{name: "HiddenColumnsAreReadableAndTyped", fields: []string{"SystemColumns"}, run: checkHiddenColumns},
	{
		name:   "SelectAliasesResolveAsTheInfoSays",
		fields: []string{"SelectAliases", "BareSelectAliases", "SelectAliasesShadowColumns", "ForwardSelectAliases"},
		run:    checkSelectAliases,
	},
	{
		name:   "ScopesFollowTheEngine",
		fields: []string{"TableNameQualifiers", "NullableCorrelatedSubqueries", "ScalarFunctionsInFrom"},
		run:    checkScopes,
	},
	{name: "NullsSortWhereTheInfoSays", fields: []string{"Ordering"}, run: checkOrdering},
	{name: "ColumnListsFollowTheEngine", fields: []string{"ColumnLists"}, run: checkColumnLists},
	{name: "ReturningFollowsTheEngine", fields: []string{"Returning"}, run: checkReturning},
	{name: "MaxParametersBindInOneStatement", fields: []string{"MaxParameters"}, run: checkMaxParameters},
	{name: "QueryTablesKeepNotNullAsTheEngineDoes", fields: []string{"QueryTablesKeepNotNull"}, run: checkQueryTablesKeepNotNull},
	{name: "ViewsOnRenameAndDropFollowTheEngine", fields: []string{"ViewsOnRename", "ViewsOnDrop"}, run: checkViewDependencies},
	{name: "RelationsOwnTheirTypes", fields: []string{"DDL.RelationRowTypes", "DDL.RefusesRecordColumns"}, run: checkRelationRowTypes},
	{name: "EnumCommentIdentifierAlias", fields: []string{"DDL.EnumCommentIdentifierAlias", "DDL.RequiredStoredType"}, run: checkEnumCommentIdentifierAlias},
	{name: "ReadOnlyEnumSchema", fields: []string{"DDL.ReadOnlyEnumSchema"}, run: checkReadOnlyEnumSchema},
	{name: "CatalogArrayTypeComments", fields: []string{"DDL.ProtectedCatalogTypeArray"}, run: checkCatalogArrayTypeComment},
	{name: "EnumArraysKeepTheirNames", fields: []string{"DDL.ProtectsEnumArrayNames"}, run: checkEnumArrayNames},
	{name: "DDLRulesHoldOnTheEngine", fields: ddlProbeFields(), run: checkDDLRules},
	{name: "ViewsFollowTheirTablesAsTheInfoSays", fields: []string{"ViewsFollowTheirTables"}, run: checkViewsFollowTheirTables},
}

// engineFactsNotObservable gives, for each Info field no probe observes, why a live probe
// cannot observe it cheaply. A DDLRules field is named DDL.Name.
var engineFactsNotObservable = map[string]string{
	"Name":                         "identity of the dialect, not a behaviour of the engine",
	"Family":                       "identity of the dialect, held by the engineprofile parity test",
	"Drivers":                      "Go driver modules the emitters choose from, not a behaviour of the engine",
	"NativeJSONSetting":            "ClickHouse cases 111 and 112 read native JSON across parts with database/sql and native drivers. TestNativeJSONOutputSettingPrecedence checks the setting.",
	"SchemaRules":                  "generated constraint names need engine-specific catalogue reads; FuzzSchemaHistory compares replayed names with the live schema",
	"OperatorFeatures":             "each operator needs operands of its own types; held by the expression-kind conformance checks and goldens",
	"Expressions":                  "each expression kind needs its own engine syntax; held by the expression-kind conformance checks and goldens",
	"Lexical":                      "tokeniser rules, held offline by the tokeniser conformance checks and lexdiff",
	"SchemaSearchPath":             "the suites isolate each test in its own schema or database, and the default namespace can be overridden per connection",
	"ServerVersion":                "chosen by the server_version option; each suite pins its engine release separately",
	"ServerVersions":               "Seagull's supported release range and default are library policy; a server reports its installed release",
	"AsyncMutations":               "only ClickHouse's ALTER TABLE UPDATE and DELETE have the form, held by the ClickHouse asyncexec integration cases",
	"ComputedTemporalAsText":       "a conversion the Go driver makes, not the engine; held by the typed value fuzz oracle",
	"FunctionOverloads":            "CREATE FUNCTION bodies are engine-specific; held by the function goldens",
	"CoalesceTypedUpToNonNullable": "a result type rule that database/sql drivers do not report reliably; held by the types fuzz oracle",
	"RecursiveTypeSteps":           "a result type rule that database/sql drivers do not report reliably; held by the types fuzz oracle",
	"DDL.AddConstraintRefusesTakenName": "SQLite has no ADD CONSTRAINT and ClickHouse needs its own DDL; " +
		"held by FuzzSchemaHistory and the replay goldens",
	"DDL.DropConstraintRefusesUnknown": "engines refuse an unknown name more widely than the catalogue can model, " +
		"so a probe cannot tell the rule apart; held by the replay goldens",
	"DDL.RedefinitionKeepsUnstated":       "ClickHouse MODIFY COLUMN only, which needs ClickHouse DDL; held by the ClickHouse replay goldens",
	"DDL.NonNullRedefinitionNeedsDefault": "ClickHouse MODIFY COLUMN only, which needs ClickHouse DDL; held by the ClickHouse replay goldens",
	"DDL.CopiedTablesKeepComment":         "ClickHouse CREATE TABLE AS only, which needs ClickHouse DDL; held by the ClickHouse replay goldens",
	"DDL.DropTableDropsView":              "ClickHouse only, which needs ClickHouse DDL; held by the ClickHouse replay goldens",
	"DDL.ColumnChecksBelongToColumn":      "observing it needs the engine's catalogue of checks; held by FuzzSchemaHistory's live comparison",
	"DDL.AddedPrimaryKeyReplacesHidden":   "observing it needs CockroachDB's catalogue of indexes; held by FuzzSchemaHistory's live comparison",
	"DDL.ColumnCommentsOnTablesOnly":      "COMMENT ON syntax is not portable; held by the CockroachDB replay goldens",
	"DDL.ViewCommentsReachMaterialized":   "materialised view syntax is not portable; held by the CockroachDB replay goldens",
	"DDL.TypeCommentsUseSessionPath":      "the session type-comment histories compare role and SQL setter choices with independently recorded enum markers",
	"DDL.CheckQualifiedTypeCommentKind":   "qualified descriptor kinds are covered by the CockroachDB 054 and 055 type comment goldens",
	"DDL.ChecksRecordReadColumns":         "observing it needs the engine's catalogue of checks; held by FuzzSchemaHistory's live comparison",
	"DDL.ForeignKeysNeedIndexes":          "observing it needs the engine's catalogue of indexes; held by FuzzSchemaHistory's live comparison",
	"DDL.ReplacedPrimaryKeyKeepsName":     "replacing a primary key is not portable DDL; held by FuzzSchemaHistory's live comparison",
	"DDL.RepeatedKeysShareIndex":          "observing it needs the engine's catalogue of indexes; held by FuzzSchemaHistory's live comparison",
	"DDL.CopiedKeysRenamed":               "CREATE TABLE LIKE differs per engine; held by the replay goldens",
	"DDL.CopiedTablesKeepIndexes":         "CREATE TABLE LIKE differs per engine; held by the replay goldens",
	"DDL.ConstraintNamesPerDatabase":      "needs a second database or schema the suites do not give the fixture; held by FuzzSchemaHistory",
	"DDL.ViewsStayInTheirDatabase":        "needs a second database the suites do not give the fixture",
	"DDL.CreateTableIsAtomic":             "a portable CREATE TABLE that fails part-way fails before it creates anything on every engine",
	"DDL.RedefinedKeyColumnsStayNotNull":  "MODIFY and CHANGE are MySQL syntax; held by the MySQL-family replay goldens",
}
