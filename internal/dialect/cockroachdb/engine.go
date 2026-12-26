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

package cockroachdb

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/dialect/postgres"
	"seagull.sh/seagull/internal/dialect/postgres/pgext"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// engineNameInt8 is the 64-bit integer engine type that CockroachDB's INT / INTEGER /
	// SERIAL family maps to, unlike PostgreSQL's 32-bit int4.
	engineNameInt8 = "int8"

	// widthInt8 is the width in bits of CockroachDB's INT family.
	widthInt8 = 64

	// engineNameFloat8 names the FLOAT8 type CockroachDB computes floating-point values in.
	engineNameFloat8 = "float8"

	// widthFloat8 is the width in bits of a FLOAT8.
	widthFloat8 = 64

	// hiddenRowIDColumn is the column CockroachDB adds to a table created without a primary
	// key. It is rowid INT8 NOT NULL DEFAULT unique_rowid(), left out of SELECT *.
	hiddenRowIDColumn = "rowid"

	// upsertKeyword opens CockroachDB's UPSERT, an INSERT that replaces the row with the
	// same primary key instead of failing on it.
	upsertKeyword = "UPSERT"
)

var (
	// functionSpecSource lists the CockroachDB signatures added to the PostgreSQL catalogue.
	//
	//go:embed functions.spec
	functionSpecSource string

	// functionSpec decodes the declarations on first use.
	functionSpec = dialectkit.EmbeddedFunctionSpec(functionSpecSource)

	// cockroachDBTypes holds the CockroachDB type names that map onto the PostgreSQL
	// engine's structured SQLType values. These are STRING and BYTES, and the INT family,
	// which is 64-bit in CockroachDB.
	//
	// Registered as extra types, they reach both the type catalogue and the type normaliser,
	// so a column declared STRING NOT NULL types as text.
	cockroachDBTypes = map[string]sqlmodel.SQLType{
		"string":  sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text"),
		"bytes":   sqlmodel.NewSQLType(sqlmodel.TypeCategoryBinary, "bytea"),
		"int":     sqlmodel.NewIntegerType(engineNameInt8, widthInt8, false),
		"integer": sqlmodel.NewIntegerType(engineNameInt8, widthInt8, false),
		"int64":   sqlmodel.NewIntegerType(engineNameInt8, widthInt8, false),
		"serial":  sqlmodel.NewIntegerType(engineNameInt8, widthInt8, false),
	}

	// postgresOnlyFunctions lists PostgreSQL functions that CockroachDB 26.4 lacks or
	// implements as stubs.
	postgresOnlyFunctions = []string{
		"array_dims", "array_fill", "array_ndims", "date_bin",
		"grouping", "isfinite", "jsonb_set_lax", "justify_days",
		"justify_hours", "justify_interval", "make_interval", "make_time", "mode",
		"normalize", "numnode", "pg_advisory_lock", "pg_advisory_lock_shared",
		"pg_notify", "pg_table_size", "pg_total_relation_size", "pg_try_advisory_lock_shared",
		"querytree", "regexp_count", "regexp_instr", "regexp_like", "regexp_match", "regexp_matches",
		"regexp_substr", "setweight", "starts_with", "strip",
		"ts_headline", "ts_rank_cd", "websearch_to_tsquery",
		"int4range", "int8range", "numrange", "tsrange", "tstzrange", "daterange", "isempty",
		"lower_inc", "upper_inc", "lower_inf", "upper_inf", "range_merge", "range_agg",
		"date_add", "date_subtract", "pg_current_xact_id", "pg_current_xact_id_if_assigned",
		"pg_indexes_size", "pg_relation_size", "point", "trim_array", "txid_current",
		"txid_current_if_assigned",
		"hashtext", "hashtextextended", "hashint2", "hashint2extended",
		"hashint4", "hashint4extended", "hashint8", "hashint8extended",
		"hashfloat4", "hashfloat4extended", "hashfloat8", "hashfloat8extended",
		"hash_numeric", "hash_numeric_extended", "hashbpchar", "hashbpcharextended",
		"hashname", "hashnameextended", "hash_array", "hash_array_extended",
		"hash_record", "hash_record_extended", "pg_sleep_for", "pg_sleep_until",
		"pg_postmaster_start_time", "pg_conf_load_time", "pg_cancel_backend",
		"pg_terminate_backend",
	}

	// retypedFunctions names the PostgreSQL built-in functions CockroachDB 26.4 has with
	// different signatures.
	retypedFunctions = []string{
		"sha224", "sha256", "sha384", "sha512", "num_nulls", "num_nonnulls", "pg_sleep",
		"abs", "mod", "power", "pow", "sign", "cbrt", "gcd", "lcm",
		"bit_and", "bit_or", "bit_xor", "sum", "random", "width_bucket",
		"btrim", "ltrim", "rtrim", "overlay", "to_tsvector",
	}

	// widenedIntegerFunctions names the PostgreSQL built-in functions that return an INT4 in
	// PostgreSQL and an INT8 in CockroachDB 26.4, as its wire types report them. scale and
	// min_scale return an INT4 in both, so they are not listed.
	widenedIntegerFunctions = []string{
		"length", "char_length", "character_length", "octet_length", "bit_length", "ascii",
		"strpos", "position", "get_byte", "get_bit", "json_array_length", "jsonb_array_length",
		"pg_column_size", "array_length", "array_lower", "array_upper",
		"array_position", "cardinality", "ntile",
	}

	// floatExtractFunctions names the PostgreSQL built-in functions that take a field of a
	// date and time, which CockroachDB 26.4 returns as a FLOAT8 where PostgreSQL's extract
	// returns a numeric.
	floatExtractFunctions = []string{"extract", "date_part"}

	// systemColumns are the columns CockroachDB 26.4 gives every table without the table
	// declaring them. It has none of PostgreSQL's xmin, cmin, xmax, cmax and ctid.
	systemColumns = []string{"tableoid"}
)

// New creates a CockroachDB dialect using the PostgreSQL parser.
//
// It applies CockroachDB's types, functions and schema rules, including hidden columns,
// and rejects unsupported PostgreSQL syntax.
//
// Takes options (...postgres.Option) which apply after the CockroachDB wiring and add to
// it, as postgres.Option describes, so a caller's extra functions, types and hooks join
// CockroachDB's rather than replacing them. Use
// postgres.Options.WithMaxTokensPerStatement or postgres.Options.WithMaxParseDepth to
// tune the parser limits, and postgres.Options.WithServerVersion to name a CockroachDB
// release.
//
// Returns *postgres.Dialect which is the CockroachDB dialect.
func New(options ...postgres.Option) *postgres.Dialect {
	return postgres.New(append([]postgres.Option{
		postgres.Options.WithName("cockroachdb"),
		postgres.WithServerVersions(dialect.BuiltinServerInfo("cockroachdb").Versions),
		postgres.Options.WithExtraTypes(cockroachDBTypes),
		postgres.WithoutBuiltinFunctions(postgresOnlyFunctions...),
		postgres.WithoutBuiltinFunctions(retypedFunctions...),
		postgres.Options.WithExtraFunctions(registerCockroachDBFunctions),
		postgres.WithPostParseHook(rejectPartitionStatements),
		postgres.WithPostParseHook(addHiddenRowID),
		postgres.WithPostParseHook(rejectMaterializedViewComments),
		postgres.WithPostParseHook(rejectExtensionDrops),
		postgres.WithFlavour(postgres.Flavour{
			CrossDatabaseRelations:          true,
			TableScopedIndexNames:           true,
			StrictColumnLists:               true,
			NoGroupingModifiers:             true,
			EmptyKeywordCalls:               true,
			ViewsOnRename:                   dialect.ViewsRefuse,
			ExpressionIndexElements:         true,
			CockroachDBClauses:              true,
			SharedObjectNamespace:           true,
			DistinctOnColumnsOnly:           true,
			AliasNamesSingleColumnFunctions: true,
			DecimalIntegerDivision:          true,
			BuiltinTrigrams:                 true,
			BuiltinFuzzyMatching:            true,
			ImplicitNarrowing:               true,
			StrictNumericArguments:          true,
			InlineIndexElements:             true,
			ComputedColumnShorthand:         true,
			NotVisibleColumns:               true,
			AsOfSystemTime:                  true,
			ParametersTypedFromContext:      true,
			TableCommandAlias:               true,
		}),
		postgres.WithSchemaRules(schemaRules{}),
		postgres.WithDDLRules(ddlRules),
		postgres.WithVersionedDDLRules(versionedDDLRules),
		postgres.WithBareAliasRefusals(cockroachDBBareAliasRefusals),
		postgres.WithReservedNames(cockroachDBReservedColumns, cockroachDBReservedTables),
		postgres.WithPostParseHook(addHashShardColumn),
		postgres.WithPostParseHook(rejectJSONArrayColumns),
		postgres.WithPostParseHook(dropRoutineInFirstSchema),
		postgres.WithInsertKeywords(upsertKeyword),
		postgres.WithRowValueTypeHook(rowValueType),
		postgres.Options.WithPromoteTypeHook(widenRealAcrossCategories),
		postgres.WithSystemColumns(systemColumns...),
		postgres.WithOrdering(dialect.OrderingSyntax{NullsFirstAscending: true, NullsFirstDescending: false, NullsByIsNull: false, DistinctNullsDefaultOnly: true}),
		postgres.Options.BuiltinQueryHooks(),
	}, options...)...)
}

// rejectPartitionStatements fails a CREATE TABLE ...
//
// PARTITION OF, ALTER TABLE ... ATTACH PARTITION or ALTER TABLE ... DETACH PARTITION,
// which PostgreSQL has and CockroachDB rejects as a syntax error. CockroachDB partitions
// a table with the PARTITION BY clause of the table itself, which creates no table per
// partition.
//
// Takes p (pgext.ParserContext) which exposes the statement's tokens, to locate the
// error.
// Takes mutation (*ast.SchemaChange) which is the parsed statement's mutation.
//
// Returns error which is a dialectkit.ParseError for a partition statement, else nil.
func rejectPartitionStatements(p pgext.ParserContext, _ pgext.StatementKind, mutation *ast.SchemaChange) error {
	if mutation == nil {
		return nil
	}
	for _, each := range append([]*ast.SchemaChange{mutation}, mutation.AdditionalMutations...) {
		_, link := each.Op.(interface{ LinkedPartition() *ast.PartitionLink })
		created := each.CreatedTable()
		if link || created != nil && created.PartitionOf != nil {
			return dialectkit.NewParseError(partitionToken(p.Tokens()),
				"CockroachDB has no PARTITION OF, ATTACH PARTITION or DETACH PARTITION; partition the table with its PARTITION BY clause")
		}
	}
	return nil
}

// partitionToken returns the PARTITION keyword of a partition statement, for the error to
// point at, or the first token when there is none.
//
// Takes tokens ([]pgext.Token) which are the statement's tokens.
//
// Returns pgext.Token which is the token to report the error at.
func partitionToken(tokens []pgext.Token) pgext.Token {
	return keywordToken(tokens, "PARTITION")
}

// addHiddenRowID adds the hidden primary-key column CockroachDB creates for tables
// without a primary key.
//
// Queries can reference the column by name. SELECT * excludes it. Its name is rowid, or
// the first available rowid_N when a declared column already uses that name.
//
// Takes mutation (*ast.SchemaChange) which is the parsed statement's mutation. A
// statement that creates no table, or a table with a primary key, is left alone.
//
// Returns error which is always nil.
func addHiddenRowID(_ pgext.ParserContext, _ pgext.StatementKind, mutation *ast.SchemaChange) error {
	created := mutation.CreatedTable()
	if created == nil || created.PartitionOf != nil ||
		len(created.InheritsTables) > 0 || len(created.PrimaryKey) > 0 {
		return nil
	}
	declared := make(map[string]struct{}, len(created.Columns))
	for index := range created.Columns {
		declared[strings.ToLower(created.Columns[index].Name)] = struct{}{}
	}
	name := hiddenRowIDColumn
	for suffix := 1; isDeclared(declared, name); suffix++ {
		name = hiddenRowIDColumn + "_" + strconv.Itoa(suffix)
	}
	rowID := sqlmodel.NewColumn(name, sqlmodel.NewIntegerType(engineNameInt8, widthInt8, false), false)
	rowID.HasDefault = true
	rowID.Hidden = true
	created.Columns = append(created.Columns, rowID)
	created.PrimaryKey = []string{name}
	return nil
}

// rejectMaterializedViewComments fails a COMMENT ON MATERIALIZED VIEW, which CockroachDB
// reads as a syntax error. CockroachDB comments on a materialized view with COMMENT ON
// VIEW.
//
// Takes p (pgext.ParserContext) which holds the statement's tokens, for the error to
// point at.
// Takes mutation (*ast.SchemaChange) which is the parsed statement's mutation.
//
// Returns error when the statement is a COMMENT ON MATERIALIZED VIEW.
func rejectMaterializedViewComments(p pgext.ParserContext, _ pgext.StatementKind, mutation *ast.SchemaChange) error {
	if mutation == nil {
		return nil
	}
	comment, ok := mutation.Op.(*ast.Comment)
	if !ok || comment.On != ast.ObjectKindMaterializedView {
		return nil
	}
	return dialectkit.NewParseError(keywordToken(p.Tokens(), "MATERIALIZED"),
		"CockroachDB has no COMMENT ON MATERIALIZED VIEW; comment on a materialized view with COMMENT ON VIEW")
}

// rejectExtensionDrops fails a DROP EXTENSION, which CockroachDB has not implemented and
// reads as a syntax error.
//
// Takes p (pgext.ParserContext) which holds the statement's tokens, for the error to
// point at.
// Takes mutation (*ast.SchemaChange) which is the parsed statement's mutation.
//
// Returns error when the statement is a DROP EXTENSION.
func rejectExtensionDrops(p pgext.ParserContext, _ pgext.StatementKind, mutation *ast.SchemaChange) error {
	if mutation == nil || mutation.Kind() != ast.MutationDropExtension {
		return nil
	}
	return dialectkit.NewParseError(keywordToken(p.Tokens(), "EXTENSION"), "CockroachDB has not implemented DROP EXTENSION")
}

// dropRoutineInFirstSchema makes an unqualified, signature-free DROP choose the first
// schema containing the routine, as CockroachDB does for functions on the search path.
//
// Takes change (*ast.SchemaChange) which holds the parsed DDL statement.
//
// Returns error which is always nil.
func dropRoutineInFirstSchema(_ pgext.ParserContext, _ pgext.StatementKind, change *ast.SchemaChange) error {
	if change == nil {
		return nil
	}
	for _, action := range append([]*ast.SchemaChange{change}, change.AdditionalMutations...) {
		if drop, ok := action.Op.(*ast.DropFunction); ok {
			drop.FirstSchema = true
		}
	}
	return nil
}

// rejectJSONArrayColumns fails a CREATE TABLE, ADD COLUMN or ALTER COLUMN ... TYPE that
// gives a column an array of JSON, which CockroachDB has not implemented as a column
// type, though a composite type's field and a query's value may be one.
//
// Takes p (pgext.ParserContext) which holds the statement's tokens, for the error to
// point at.
// Takes mutation (*ast.SchemaChange) which is the parsed statement's mutation.
//
// Returns error when a column it declares is an array of JSON.
func rejectJSONArrayColumns(p pgext.ParserContext, _ pgext.StatementKind, mutation *ast.SchemaChange) error {
	if mutation == nil {
		return nil
	}
	for _, action := range append([]*ast.SchemaChange{mutation}, mutation.AdditionalMutations...) {
		var columns []sqlmodel.Column
		switch op := action.Op.(type) {
		case *ast.AddColumn:
			columns = op.Columns
		case *ast.AlterColumn:
			switch value := op.Action.(type) {
			case *ast.SetColumnType:
				columns = []sqlmodel.Column{value.Definition}
			case *ast.ReplaceColumn:
				columns = []sqlmodel.Column{value.Definition}
			}
		case *ast.CreateTable:
			columns = op.Columns
		}
		for index := range columns {
			column := &columns[index]
			if column.IsArray && column.SQLType.Category == sqlmodel.TypeCategoryJSON {
				return dialectkit.NewParseError(jsonToken(p.Tokens()),
					"CockroachDB has not implemented arrays of JSON as a column type; store a JSON array instead")
			}
		}
	}
	return nil
}

// jsonToken returns the first JSON or JSONB keyword, for an error to point at, or the
// first token when there is none.
//
// Takes tokens ([]pgext.Token) which are the statement's tokens.
//
// Returns pgext.Token which is the token to report the error at.
func jsonToken(tokens []pgext.Token) pgext.Token {
	for _, token := range tokens {
		if token.IsKeyword(pgext.TokenIdentifier, "JSONB") || token.IsKeyword(pgext.TokenIdentifier, "JSON") {
			return token
		}
	}
	return keywordToken(tokens, "JSONB")
}

// keywordToken returns the first token that is the keyword, for an error to point at, or
// the first token when none is.
//
// Takes tokens ([]pgext.Token) which are the statement's tokens.
// Takes keyword (string) which is the keyword.
//
// Returns pgext.Token which is the token to report the error at.
func keywordToken(tokens []pgext.Token, keyword string) pgext.Token {
	for _, token := range tokens {
		if token.IsKeyword(pgext.TokenIdentifier, keyword) {
			return token
		}
	}
	if len(tokens) == 0 {
		return pgext.Token{}
	}
	return tokens[0]
}

// registerCockroachDBFunctions adds the declared CockroachDB signatures, then applies the
// statistical overloads and type adjustments inherited from PostgreSQL.
//
// Takes builder (*postgres.FunctionCatalogueBuilder) which receives the extra function
// signatures.
func registerCockroachDBFunctions(builder *postgres.FunctionCatalogueBuilder) {
	if err := builder.RegisterFunctionSpec(functionSpec); err != nil {
		builder.ReportError(fmt.Errorf("registering the CockroachDB functions: %w", err))
	}
	registerVariadicValueFunctions(builder)
	registerConditionalNumericFunctions(builder)
	registerStatisticalAggregates(builder)
	for _, overload := range builder.Catalogue.Functions["round"] {
		if len(overload.Arguments) == 2 {
			overload.Arguments[1].Type = builder.Bigint()
		}
	}
	retypeResults(builder, widenedIntegerFunctions, sqlmodel.TypeCategoryInteger, builder.Bigint())
	retypeResults(builder, floatExtractFunctions, sqlmodel.TypeCategoryDecimal, builder.Float8())
}

// registerVariadicValueFunctions registers the SHA digests and the NULL counters as
// CockroachDB 26.4 has them. Each takes one or more values of any type, the digests
// return hexadecimal text where PostgreSQL returns bytea, and num_nulls and num_nonnulls
// count into an INT8.
//
// Takes builder (*postgres.FunctionCatalogueBuilder) which receives the signatures.
func registerVariadicValueFunctions(builder *postgres.FunctionCatalogueBuilder) {
	value := builder.Args(postgres.Arg{Name: "value", Type: builder.Any()})
	for _, name := range []string{"sha1", "sha224", "sha256", "sha384", "sha512"} {
		digest := builder.NullOnNull(name, value, builder.Text())
		digest.IsVariadic = true
		digest.MinArguments = 1
	}
	for _, name := range []string{"num_nulls", "num_nonnulls"} {
		counted := builder.NeverNull(name, value, builder.Bigint())
		counted.IsVariadic = true
		counted.MinArguments = 1
	}
}

// registerConditionalNumericFunctions selects overloads by the configured type
// categories.
//
// Takes builder (*postgres.FunctionCatalogueBuilder) which receives the signatures.
func registerConditionalNumericFunctions(builder *postgres.FunctionCatalogueBuilder) {
	numbers := []sqlmodel.SQLType{builder.Float8(), builder.Bigint(), builder.Numeric()}
	for index := range numbers {
		number := &numbers[index]
		if number.Category != sqlmodel.TypeCategoryInteger {
			builder.NullOnNull("cbrt", builder.Args(postgres.Arg{Name: "x", Type: *number}), *number)
		}
		if number.Category != sqlmodel.TypeCategoryFloat {
			for _, name := range []string{"gcd", "lcm"} {
				builder.NullOnNull(name, builder.Args(postgres.Arg{Name: "a", Type: *number}, postgres.Arg{Name: "b", Type: *number}), *number)
			}
		}
	}
}

// statisticalAggregates names the aggregates of two numbers, which CockroachDB takes over
// any pairing of INT8, DECIMAL and FLOAT8 where PostgreSQL reads both as FLOAT8.
var statisticalAggregates = []string{
	"corr", "covar_pop", "covar_samp", "regr_avgx", "regr_avgy", "regr_count", "regr_intercept",
	"regr_r2", "regr_slope", "regr_sxx", "regr_sxy", "regr_syy",
}

// registerStatisticalAggregates registers statistical aggregates for INT8, DECIMAL and
// FLOAT8 pairs.
//
// The PostgreSQL catalogue supplies the FLOAT8-only overloads. regr_count returns INT8
// and the remaining aggregates return FLOAT8.
//
// Takes builder (*postgres.FunctionCatalogueBuilder) which receives the signatures.
func registerStatisticalAggregates(builder *postgres.FunctionCatalogueBuilder) {
	numbers := []sqlmodel.SQLType{builder.Bigint(), builder.Numeric(), builder.Float8()}
	for _, name := range statisticalAggregates {
		register, result := builder.CalledOnNull, builder.Float8()
		if name == "regr_count" {
			register, result = builder.NeverNull, builder.Bigint()
		}
		for y := range numbers {
			for x := range numbers {
				if numbers[y].EngineName == engineNameFloat8 && numbers[x].EngineName == engineNameFloat8 {
					continue
				}
				arguments := builder.Args(postgres.Arg{Name: "y", Type: numbers[y]}, postgres.Arg{Name: "x", Type: numbers[x]})
				register(name, arguments, result).IsAggregate = true
			}
		}
	}
}

// retypeResults gives the built-in functions of some names, where they return a value of
// a category, the type CockroachDB 26.4 returns in its place.
//
// Takes builder (*postgres.FunctionCatalogueBuilder) which holds the signatures.
// Takes names ([]string) which name the functions.
// Takes category (sqlmodel.SQLTypeCategory) which is the category of the results to
// change.
// Takes returnType (sqlmodel.SQLType) which is the type CockroachDB returns.
func retypeResults(builder *postgres.FunctionCatalogueBuilder, names []string, category sqlmodel.SQLTypeCategory, returnType sqlmodel.SQLType) {
	for _, name := range names {
		for _, signature := range builder.Catalogue.Functions[name] {
			if signature.ReturnType.Category == category && signature.ReturnTypeFromArgument == 0 {
				signature.ReturnType = returnType
			}
		}
	}
}

// widenRealAcrossCategories widens a REAL to a FLOAT8 where it meets a number of another
// category, as CockroachDB does in a CASE, COALESCE or GREATEST.
//
// Takes left (sqlmodel.SQLType) which is one operand's type.
// Takes right (sqlmodel.SQLType) which is the other's.
//
// Returns *sqlmodel.SQLType which is FLOAT8, or nil to leave the pair to PostgreSQL's
// rule.
func widenRealAcrossCategories(left, right sqlmodel.SQLType) *sqlmodel.SQLType {
	promoted, across := dialectkit.PromoteAcrossNumericCategories(left, right)
	if !across || promoted.Category != sqlmodel.TypeCategoryFloat || promoted.Width == widthFloat8 {
		return nil
	}
	widened := sqlmodel.NewFloatType(engineNameFloat8, widthFloat8)
	return &widened
}

// isDeclared reports whether a CREATE TABLE declares a column of a name.
//
// Takes declared (map[string]struct{}) which holds the lower-cased names of the table's
// columns.
// Takes name (string) which is the lower-case name.
//
// Returns bool which is true when one of its columns has the name.
func isDeclared(declared map[string]struct{}, name string) bool {
	_, found := declared[name]
	return found
}
