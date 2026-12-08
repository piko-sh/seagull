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

package mariadb

import (
	_ "embed"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/dialect/mysql"
	"seagull.sh/seagull/internal/sqlmodel"
)

// percentileArguments is the number of arguments a percentile function takes, the
// fraction and the value its WITHIN GROUP clause sorts.
const percentileArguments = 2

var (
	// functionSpecSource holds MariaDB's additions to and replacements for MySQL's function
	// signatures.
	//
	//go:embed functions.spec
	functionSpecSource string

	// functionSpec decodes the MariaDB signatures once, when a dialect first uses them.
	functionSpec = dialectkit.EmbeddedFunctionSpec(functionSpecSource)

	// mariaDBTypes holds MariaDB's additional UUID, address and vector column types.
	//
	// INET4 and INET6 are text, and VECTOR values are packed binary data.
	mariaDBTypes = map[string]sqlmodel.SQLType{
		"uuid":   sqlmodel.NewSQLType(sqlmodel.TypeCategoryUUID, "uuid"),
		"inet4":  sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "inet4"),
		"inet6":  sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "inet6"),
		"vector": sqlmodel.NewSQLType(sqlmodel.TypeCategoryBinary, "vector"),
	}

	// mySQLOnlyFunctions names the MySQL built-in functions MariaDB 12.3 rejects as unknown,
	// those it takes fewer arguments of or without OVER, and the address tests it types
	// differently. The flavour then registers its signatures for the names it supports.
	mySQLOnlyFunctions = []string{
		"any_value", "grouping", "regexp_like", "uuid_to_bin", "bin_to_uuid", "is_uuid",
		"json_storage_size", "json_schema_validation_report",
		"regexp_instr", "regexp_substr", "regexp_replace", "lag", "lead",
		"is_ipv4", "is_ipv6", "is_ipv4_mapped", "is_ipv4_compat", "last_value",
	}

	// mariaDBTypeModifierRanges holds MariaDB 12.3's limits where they differ from MySQL's.
	// DECIMAL takes a scale of up to 38, BIT(0) and YEAR of any width are taken, and a
	// conversion to FLOAT takes no precision.
	mariaDBTypeModifierRanges = mysql.TypeModifierRanges{DecimalScale: 38, ZeroBits: true, AnyYearWidth: true,
		CastFloatPrecisionRefused: true}

	// derivedColumnListsFrom is the first MariaDB release that takes a column list after a
	// derived table's alias. 11.4 refuses one and 11.8 takes one, as the live probes show.
	derivedColumnListsFrom = dialect.ServerVersion{Major: 11, Minor: 8, Patch: 0}
)

// New creates a MariaDB dialect using the MySQL parser.
//
// It applies MariaDB's types, functions and syntax rules. Caller options are applied
// afterwards, allowing further configuration and overrides of MariaDB's defaults.
//
// Takes options (...mysql.Option) which further configure the dialect after the MariaDB
// defaults. The server release selects MariaDB rules, including derived column lists from
// 11.8.
//
// Returns *mysql.Dialect which is the MariaDB dialect.
func New(options ...mysql.Option) *mysql.Dialect {
	return mysql.New(append([]mysql.Option{
		mysql.Options.WithName("mariadb"),
		mysql.WithServerVersions(dialect.BuiltinServerInfo("mariadb").Versions),
		mysql.Options.WithExtraTypes(mariaDBTypes),
		mysql.WithReturning(ast.DataChangeInsert | ast.DataChangeDelete),
		mysql.WithFlavour(mysql.Flavour{
			JSONArrowsUnavailable:             true,
			InsertRowAliasUnavailable:         true,
			TableStatementUnavailable:         true,
			DeleteIndexHints:                  true,
			CommonTableHintsRefused:           true,
			JSONValueReturningUnavailable:     true,
			Sequences:                         true,
			OffsetFetch:                       true,
			RollupForbidsOrderBy:              true,
			NoRollupFunction:                  true,
			CreateOrReplace:                   true,
			BindParametersAtExecution:         true,
			FoldNegatedLiterals:               true,
			ReferencesNeedColumns:             true,
			MariaDBColumnDefinitions:          true,
			NoDropCheck:                       true,
			SubqueryValuesFunctionUnavailable: true,
		}),
		mysql.WithUngroupedColumns(dialect.UngroupedColumnsNullable),
		mysql.WithDerivedColumnListsFrom(derivedColumnListsFrom),
		mysql.WithAliasRefusals(mariaDBAliasRefusals, mariaDBBareAliasRefusals),
		mysql.WithTypeModifierRanges(mariaDBTypeModifierRanges),
		mysql.WithDroppedColumnIndexes(ast.ColumnIndexesPreserveUnique),
		mysql.WithSchemaRules(schemaRules{}),
		mysql.WithDDLRules(ddlRules),
		mysql.WithoutBuiltinFunctions(mySQLOnlyFunctions...),
		mysql.WithFlavourFunctionSpec(functionSpec),
		mysql.Options.WithExtraFunctions(registerAddressTests),
		mysql.WithFunctionCallHook(shiftParameterIntoString),
		mysql.WithFunctionCallHook(typeDiscretePercentile),
		mysql.Options.BuiltinQueryHooks(),
	}, options...)...)
}

// shiftParameterIntoString resolves MariaDB date arithmetic over parameters as text. The
// shifted value is the one MySQL's own typing of the call follows, as
// mysql.ShiftedDateArgument reports it.
//
// Invalid date values may produce NULL. Other calls fall through to MySQL's rules.
//
// Takes name (string) which is the lower-cased function name.
// Takes argumentTypes ([]sqlmodel.SQLType) which are the call's argument types.
//
// Returns *ast.FunctionResolution which types the call, or nil to decline.
func shiftParameterIntoString(name string, argumentTypes []sqlmodel.SQLType) *ast.FunctionResolution {
	shifted, shifts := mysql.ShiftedDateArgument(name)
	if !shifts || len(argumentTypes) <= shifted || argumentTypes[shifted].Category != sqlmodel.TypeCategoryUnknown {
		return nil
	}
	return &ast.FunctionResolution{
		ReturnType:        sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "varchar"),
		NullableBehaviour: sqlmodel.FunctionNullableCalledOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}
}

// typeDiscretePercentile types PERCENTILE_DISC as the value its WITHIN GROUP clause
// sorts, which the parser passes as its second argument.
//
// It returns one of the values, or NULL over a window of NULLs. Other calls fall through.
//
// Takes name (string) which is the lower-cased function name.
// Takes argumentTypes ([]sqlmodel.SQLType) which are the call's argument types.
//
// Returns *ast.FunctionResolution which types the call, or nil to decline.
func typeDiscretePercentile(name string, argumentTypes []sqlmodel.SQLType) *ast.FunctionResolution {
	if name != "percentile_disc" || len(argumentTypes) != percentileArguments {
		return nil
	}
	return &ast.FunctionResolution{
		ReturnType:        argumentTypes[1],
		NullableBehaviour: sqlmodel.FunctionNullableCalledOnNull,
		NullingArgument:   0,
		DataAccess:        sqlmodel.DataAccessReadOnly,
		IsAggregate:       false,
		ReturnsSet:        false,
		ElementsKnown:     false,
	}
}

// registerAddressTests adds MariaDB's IP-address predicate signatures.
//
// Their results are integers and remain non-null even for NULL arguments.
//
// Takes builder (*mysql.FunctionCatalogueBuilder) which receives the signatures.
func registerAddressTests(builder *mysql.FunctionCatalogueBuilder) {
	text := builder.Args(mysql.Arg{Name: "expression", Type: builder.Text()})
	binary := builder.Args(mysql.Arg{Name: "expression", Type: builder.Varbinary()})
	builder.NeverNull("is_ipv4", text, builder.Integer())
	builder.NeverNull("is_ipv6", text, builder.Integer())
	builder.NeverNull("is_ipv4_mapped", binary, builder.Integer())
	builder.NeverNull("is_ipv4_compat", binary, builder.Integer())
}
