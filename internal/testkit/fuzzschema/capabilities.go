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

package fuzzschema

import (
	"slices"

	"seagull.sh/seagull/internal/testkit/engineprofile"
	"seagull.sh/seagull/internal/testkit/fuzzcase"
)

const (
	// statusSupported marks a feature histories use.
	statusSupported = "supported"

	// statusUnsupported marks a feature the engine lacks.
	statusUnsupported = "unsupported"
)

const (
	// reasonNoAlterColumn explains SQLite's missing column alterations.
	reasonNoAlterColumn = "SQLite has no ALTER COLUMN, so a column's type, default or nullability changes only by rebuilding the table."

	// reasonCreateOnly explains constraints SQLite declares only in CREATE TABLE.
	reasonCreateOnly = "SQLite adds constraints only in CREATE TABLE."

	// reasonDuckDBCreateOnly explains constraints DuckDB declares only in CREATE TABLE.
	reasonDuckDBCreateOnly = "DuckDB has no ALTER TABLE ADD CONSTRAINT or DROP CONSTRAINT for this constraint."

	// reasonNoConstraint explains ClickHouse's missing relational constraints.
	reasonNoConstraint = "ClickHouse has no unique or foreign key constraints."

	// reasonFixedKey explains ClickHouse's fixed sorting key.
	reasonFixedKey = "A ClickHouse MergeTree table's primary key is its sorting key, fixed by CREATE TABLE."

	// reasonCockroachKey explains CockroachDB's mandatory primary key.
	reasonCockroachKey = "A CockroachDB table always has a primary key. ALTER PRIMARY KEY replaces it and keeps the old one as a unique index, which the model does not follow."

	// reasonNoSequence explains engines without sequences.
	reasonNoSequence = "The engine has no sequences."

	// reasonNoMaterialised explains engines without materialised views.
	reasonNoMaterialised = "The engine has no materialised views."

	// reasonNoEnumType explains engines whose enums are column types only.
	reasonNoEnumType = "The engine declares enums inline in a column type, with no enum type object."

	// reasonNoPartition explains engines without declarative partitions.
	reasonNoPartition = "The engine has no partitioned tables."

	// reasonPartitionNotTable explains engines whose partitions are not tables.
	reasonPartitionNotTable = "The engine's partitions are storage of one table, not tables, so none can be detached."

	// reasonNamespaceDatabase explains engines whose schemas are databases.
	reasonNamespaceDatabase = "A schema of this engine is a database outside the suite's isolated one, which the history cannot own, so it is not modelled."

	// reasonNoPosition explains engines without column position clauses.
	reasonNoPosition = "The engine appends every added column. It has no FIRST or AFTER clause."

	// reasonNoRedefine explains engines without MODIFY and CHANGE COLUMN.
	reasonNoRedefine = "Only MySQL and MariaDB redefine a whole column with MODIFY or CHANGE COLUMN."

	// reasonDropTableView explains engines whose DROP TABLE refuses views.
	reasonDropTableView = "Only ClickHouse drops a materialised view with DROP TABLE."

	// reasonOnlyClickHouse explains a ClickHouse spelling other engines lack.
	reasonOnlyClickHouse = "Only ClickHouse restates a whole column type with MODIFY COLUMN and keeps its default. Other engines' type changes are operation/alter-type."

	// reasonNoNamespace explains engines whose histories have one schema.
	reasonNoNamespace = "The engine's histories use one schema, so no foreign key crosses schemas."

	// reasonNoArray explains engines without array columns.
	reasonNoArray = "The engine has no array column type."

	// reasonNoZone explains engines without a zone-aware timestamp.
	reasonNoZone = "The engine has no zone-aware timestamp type; MySQL and MariaDB TIMESTAMP converts through the session zone but stores no offset."

	// reasonNoDefaultName explains engines whose unnamed constraints no statement drops by a
	// name.
	reasonNoDefaultName = "The engine gives an unnamed constraint no name a statement can drop it by, so histories name every constraint."

	// reasonNoUUID explains engines without a UUID type.
	reasonNoUUID = "The engine has no UUID type."
)

// unsupported maps each feature to the engines lacking it, with the reason.
var unsupported = map[string]map[string]string{
	featureAlterType: {engineprofile.SQLite: reasonNoAlterColumn,
		engineprofile.CockroachDB: "CockroachDB changes a column's type only behind the experimental enable_experimental_alter_column_type_general setting, outside a transaction."},
	featureSetDefault:   {engineprofile.SQLite: reasonNoAlterColumn},
	featureDropDefault:  {engineprofile.SQLite: reasonNoAlterColumn},
	featureSetNotNull:   {engineprofile.SQLite: reasonNoAlterColumn},
	featureDropNotNull:  {engineprofile.SQLite: reasonNoAlterColumn},
	featureAddCheck:     {engineprofile.SQLite: reasonCreateOnly, engineprofile.DuckDB: reasonDuckDBCreateOnly},
	featureDropCheck:    {engineprofile.SQLite: reasonCreateOnly, engineprofile.DuckDB: reasonDuckDBCreateOnly},
	featureCreateUnique: {engineprofile.ClickHouse: reasonNoConstraint},
	featureAddUnique:    {engineprofile.ClickHouse: reasonNoConstraint},
	featureDropUnique:   {engineprofile.ClickHouse: reasonNoConstraint},
	featureAddPrimaryKey: {engineprofile.SQLite: reasonCreateOnly, engineprofile.ClickHouse: reasonFixedKey, engineprofile.CockroachDB: reasonCockroachKey,
		engineprofile.DuckDB: reasonDuckDBCreateOnly},
	featureDropPrimaryKey: {engineprofile.SQLite: reasonCreateOnly, engineprofile.ClickHouse: reasonFixedKey, engineprofile.CockroachDB: reasonCockroachKey,
		engineprofile.DuckDB: reasonDuckDBCreateOnly},
	featureCreateForeignKey: {engineprofile.ClickHouse: reasonNoConstraint},
	featureAddForeignKey:    {engineprofile.SQLite: reasonCreateOnly, engineprofile.DuckDB: reasonDuckDBCreateOnly, engineprofile.ClickHouse: reasonNoConstraint},
	featureDropForeignKey:   {engineprofile.SQLite: reasonCreateOnly, engineprofile.DuckDB: reasonDuckDBCreateOnly, engineprofile.ClickHouse: reasonNoConstraint},
	featureSequence:         {engineprofile.MySQL: reasonNoSequence, engineprofile.SQLite: reasonNoSequence, engineprofile.ClickHouse: reasonNoSequence},
	featureMaterialised: {engineprofile.MySQL: reasonNoMaterialised, engineprofile.MariaDB: reasonNoMaterialised, engineprofile.SQLite: reasonNoMaterialised,
		engineprofile.DuckDB: reasonNoMaterialised},
	featureAddGenerated: {engineprofile.DuckDB: "DuckDB declares generated columns only in CREATE TABLE."},
	featureEnumType: {engineprofile.SQLite: "SQLite has no enums.", engineprofile.MySQL: reasonNoEnumType, engineprofile.MariaDB: reasonNoEnumType,
		engineprofile.ClickHouse: reasonNoEnumType},
	featureEnumValue: {engineprofile.SQLite: "SQLite has no enums.", engineprofile.MySQL: reasonNoEnumType, engineprofile.MariaDB: reasonNoEnumType,
		engineprofile.ClickHouse: reasonNoEnumType, engineprofile.DuckDB: "DuckDB cannot add a value to an enum type."},
	featurePartition: {engineprofile.CockroachDB: "CockroachDB partitioning needs an enterprise licence.", engineprofile.DuckDB: reasonNoPartition,
		engineprofile.SQLite: reasonNoPartition},
	featureDetach: {engineprofile.MySQL: reasonPartitionNotTable, engineprofile.MariaDB: reasonPartitionNotTable, engineprofile.ClickHouse: reasonPartitionNotTable,
		engineprofile.CockroachDB: reasonNoPartition, engineprofile.DuckDB: reasonNoPartition, engineprofile.SQLite: reasonNoPartition},
	featureNamespace: {engineprofile.SQLite: "A SQLite schema is an attached database file, which a migration cannot create.",
		engineprofile.MySQL: reasonNamespaceDatabase, engineprofile.MariaDB: reasonNamespaceDatabase, engineprofile.ClickHouse: reasonNamespaceDatabase},
	featureDropNamespace: {engineprofile.SQLite: "A SQLite schema is an attached database file, which a migration cannot create.",
		engineprofile.MySQL: reasonNamespaceDatabase, engineprofile.MariaDB: reasonNamespaceDatabase, engineprofile.ClickHouse: reasonNamespaceDatabase},
	featureRenameKeyed: {engineprofile.DuckDB: "DuckDB refuses to rename a column a key or index uses.",
		engineprofile.ClickHouse: "ClickHouse has no unique or foreign keys, and refuses to rename a sorting key column."},
	featureRenameReferenced: {engineprofile.DuckDB: "DuckDB refuses to alter a table another table's foreign key references.",
		engineprofile.ClickHouse: reasonNoConstraint},
	featureDropMaterialisedTable: {engineprofile.Postgres: reasonDropTableView, engineprofile.CockroachDB: reasonDropTableView, engineprofile.TimescaleDB: reasonDropTableView,
		engineprofile.MySQL: reasonDropTableView, engineprofile.MariaDB: reasonDropTableView, engineprofile.SQLite: reasonDropTableView, engineprofile.DuckDB: reasonDropTableView},
	featureCrossSchemaKey: {engineprofile.SQLite: reasonNoNamespace, engineprofile.MySQL: reasonNoNamespace, engineprofile.MariaDB: reasonNoNamespace,
		engineprofile.ClickHouse: reasonNoNamespace, engineprofile.DuckDB: "DuckDB keeps a foreign key within its table's schema."},
	featureModifyDefaulted: {engineprofile.Postgres: reasonOnlyClickHouse, engineprofile.CockroachDB: reasonOnlyClickHouse, engineprofile.TimescaleDB: reasonOnlyClickHouse,
		engineprofile.MySQL: reasonOnlyClickHouse, engineprofile.MariaDB: reasonOnlyClickHouse, engineprofile.SQLite: reasonOnlyClickHouse, engineprofile.DuckDB: reasonOnlyClickHouse},
	featurePosition: {engineprofile.Postgres: reasonNoPosition, engineprofile.CockroachDB: reasonNoPosition, engineprofile.TimescaleDB: reasonNoPosition,
		engineprofile.SQLite: reasonNoPosition, engineprofile.DuckDB: reasonNoPosition},
	featureRedefine: {engineprofile.Postgres: reasonNoRedefine, engineprofile.CockroachDB: reasonNoRedefine, engineprofile.TimescaleDB: reasonNoRedefine,
		engineprofile.SQLite: reasonNoRedefine, engineprofile.DuckDB: reasonNoRedefine, engineprofile.ClickHouse: reasonNoRedefine},
	featureDefaultName: {engineprofile.SQLite: reasonNoDefaultName, engineprofile.DuckDB: reasonNoDefaultName, engineprofile.ClickHouse: reasonNoDefaultName},
	featureNameClash: {engineprofile.Postgres: reasonPerTableNames, engineprofile.CockroachDB: reasonPerTableNames, engineprofile.TimescaleDB: reasonPerTableNames,
		engineprofile.MariaDB: reasonPerTableNames, engineprofile.SQLite: reasonPerTableNames, engineprofile.DuckDB: reasonPerTableNames, engineprofile.ClickHouse: reasonPerTableNames},
	featureColumnConstraint:    {engineprofile.SQLite: reasonNoDefaultName, engineprofile.DuckDB: reasonNoDefaultName, engineprofile.ClickHouse: reasonNoDefaultName},
	familyFeature(FamilyUUID):  {engineprofile.SQLite: reasonNoUUID, engineprofile.MySQL: reasonNoUUID},
	familyFeature(FamilyArray): {engineprofile.SQLite: reasonNoArray, engineprofile.MySQL: reasonNoArray, engineprofile.MariaDB: reasonNoArray},
	familyFeature(FamilyTimestamp): {
		engineprofile.ClickHouse: "A ClickHouse DateTime64 stores an instant, shown in the column's or the server's zone, so it is always zone-aware."},
	familyFeature(FamilyTimestampTZ): {engineprofile.SQLite: "SQLite has no zone-aware timestamp type.", engineprofile.MySQL: reasonNoZone,
		engineprofile.MariaDB: reasonNoZone},
	familyFeature(FamilyJSON): {engineprofile.SQLite: "SQLite stores JSON as TEXT; it has no JSON type.",
		engineprofile.MariaDB:    "MariaDB JSON is LONGTEXT with an implicit json_valid CHECK, so its catalogue shows text.",
		engineprofile.ClickHouse: "The ClickHouse JSON type changed shape across 24.x and 25.x releases, so it is not modelled."},
	familyFeature(FamilyBinary): {engineprofile.ClickHouse: "ClickHouse String holds bytes and text alike, with no separate binary type."},
	familyFeature(FamilyEnum):   {engineprofile.SQLite: "SQLite has no enums."},
}

// allFeatures lists every feature a history can use, in a stable order.
var allFeatures = []string{featureCreateTable, featureDropTable, featureRecreate, featureRenameTable, featureAddColumn,
	featurePosition, featureModifyDefaulted, featureDropColumn, featureRenameColumn, featureRenameKeyed, featureRenameReferenced, featureCrossSchemaKey,
	featureDropMaterialisedTable, featureRedefine, featureAlterType, featureSetDefault,
	featureDropDefault, featureSetNotNull, featureDropNotNull, featureCreateCheck, featureAddCheck, featureDropCheck,
	featureCreateUnique, featureAddUnique, featureDropUnique, featureCreatePrimaryKey, featureAddPrimaryKey,
	featureDropPrimaryKey, featureCreateForeignKey, featureAddForeignKey, featureDropForeignKey, featureSequence,
	featureView, featureMaterialised, featureCreateGenerated, featureAddGenerated, featureEnumType, featureEnumValue,
	featurePartition, featureDetach, featureNamespace, featureDropNamespace, featureDefaultName, featureColumnConstraint, featureNameClash}

// Supported reports whether the package models an engine.
//
// Takes engine (string) which names the dialect.
//
// Returns bool which is true for the eight modelled engines.
func Supported(engine string) bool {
	return slices.Contains([]string{engineprofile.Postgres, engineprofile.CockroachDB, engineprofile.TimescaleDB, engineprofile.MySQL, engineprofile.MariaDB,
		engineprofile.SQLite, engineprofile.DuckDB, engineprofile.ClickHouse}, engine)
}

// Capabilities lists every feature with whether the engine's histories use it, and the
// reason for each feature they leave out.
//
// Takes engine (string) which names the dialect.
//
// Returns []fuzzcase.Capability which records supported, unsupported and steered
// features.
func Capabilities(engine string) []fuzzcase.Capability {
	if !Supported(engine) {
		return nil
	}
	features := slices.Clone(allFeatures)
	for _, family := range allFamilies {
		features = append(features, familyFeature(family))
	}
	result := make([]fuzzcase.Capability, 0, len(features))
	for _, feature := range features {
		capability := fuzzcase.Capability{Feature: feature, NativeType: "", CastType: "", Status: statusSupported, Reason: ""}
		if reason, ok := unsupported[feature][engine]; ok {
			capability.Status, capability.Reason = statusUnsupported, reason
		}
		result = append(result, capability)
	}
	return result
}

// supports reports whether the engine has a feature.
//
// Takes engine (string) which names the dialect.
// Takes feature (string) which names the feature.
//
// Returns bool which is false when the engine lacks the feature.
func supports(engine, feature string) bool {
	_, missing := unsupported[feature][engine]
	return !missing
}

// familyFeature names the coverage feature of a type family.
//
// Takes family (string) which is a Family constant.
//
// Returns string which is the feature name.
func familyFeature(family string) string {
	return "family/" + family
}
