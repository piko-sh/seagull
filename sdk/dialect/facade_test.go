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

package dialect_test

import (
	"testing"

	"seagull.sh/seagull/internal/apitest"
	dialectport "seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/sqlmodel"
	"seagull.sh/seagull/sdk/dialect"
)

func TestDialectFacadeAPI(t *testing.T) {
	t.Parallel()

	surface := apitest.Surface{
		"TypeDeclaration": dialect.TypeDeclaration{},
		"Dialect":         dialect.Dialect{},
		"Facts":           dialect.Facts{},

		"Placeholders":     dialect.Placeholders{},
		"PlaceholderSigil": dialect.PlaceholderSigil{},

		"PlaceholderKind": dialect.PlaceholderKind(0),

		"PlaceholderNumbered":  dialect.PlaceholderNumbered,
		"PlaceholderAnonymous": dialect.PlaceholderAnonymous,
		"PlaceholderNamed":     dialect.PlaceholderNamed,

		"DataChange": dialect.DataChange(0),

		"DataChangeInsert": dialect.DataChangeInsert,
		"DataChangeUpdate": dialect.DataChangeUpdate,
		"DataChangeDelete": dialect.DataChangeDelete,
		"DataChangeMerge":  dialect.DataChangeMerge,

		"Catalogue":       dialect.Catalogue{},
		"Schema":          dialect.Schema{},
		"RangeType":       dialect.RangeType{},
		"TypeArray":       dialect.TypeArray{},
		"Table":           dialect.Table{},
		"Column":          dialect.Column{},
		"TableName":       dialect.TableName{},
		"ColumnOrigin":    dialect.ColumnOrigin{},
		"MigrationOrigin": dialect.MigrationOrigin{},
		"SQLType":         dialect.SQLType{},

		"SQLTypeCategory": dialect.SQLTypeCategory(0),

		"TypeCategoryInteger":        dialect.TypeCategoryInteger,
		"TypeCategoryFloat":          dialect.TypeCategoryFloat,
		"TypeCategoryDecimal":        dialect.TypeCategoryDecimal,
		"TypeCategoryBoolean":        dialect.TypeCategoryBoolean,
		"TypeCategoryText":           dialect.TypeCategoryText,
		"TypeCategoryBinary":         dialect.TypeCategoryBinary,
		"TypeCategoryTemporal":       dialect.TypeCategoryTemporal,
		"TypeCategoryJSON":           dialect.TypeCategoryJSON,
		"TypeCategoryUUID":           dialect.TypeCategoryUUID,
		"TypeCategoryNetwork":        dialect.TypeCategoryNetwork,
		"TypeCategoryGeometric":      dialect.TypeCategoryGeometric,
		"TypeCategoryEnum":           dialect.TypeCategoryEnum,
		"TypeCategoryComposite":      dialect.TypeCategoryComposite,
		"TypeCategoryArray":          dialect.TypeCategoryArray,
		"TypeCategoryRange":          dialect.TypeCategoryRange,
		"TypeCategoryStruct":         dialect.TypeCategoryStruct,
		"TypeCategoryMap":            dialect.TypeCategoryMap,
		"TypeCategoryUnion":          dialect.TypeCategoryUnion,
		"TypeCategoryUnknown":        dialect.TypeCategoryUnknown,
		"TypeCategoryAggregateState": dialect.TypeCategoryAggregateState,

		"TemporalKind":          dialect.TemporalKind(0),
		"TemporalKindDate":      dialect.TemporalKindDate,
		"TemporalKindTime":      dialect.TemporalKindTime,
		"TemporalKindTimestamp": dialect.TemporalKindTimestamp,
		"TemporalKindInterval":  dialect.TemporalKindInterval,

		"GeneratedKind":       dialect.GeneratedKind(0),
		"GeneratedKindEngine": dialect.GeneratedKindEngine,

		"MaxTypeDepth":         dialect.MaxTypeDepth,
		"ServerVersionPattern": dialect.ServerVersionPattern,
		"NewSQLType":           dialect.NewSQLType,
		"NewColumn":            dialect.NewColumn,

		"ArgumentReading":                      dialect.ArgumentReading{},
		"ColumnOverride":                       dialect.ColumnOverride{},
		"CompositeType":                        dialect.CompositeType{},
		"Constraint":                           dialect.Constraint{},
		"ConstraintCheck":                      dialect.ConstraintCheck,
		"ConstraintForeignKey":                 dialect.ConstraintForeignKey,
		"ConstraintKind":                       dialect.ConstraintKind(0),
		"ConstraintNotNull":                    dialect.ConstraintNotNull,
		"ConstraintPrimaryKey":                 dialect.ConstraintPrimaryKey,
		"ConstraintUnique":                     dialect.ConstraintUnique,
		"DataAccessModifiesData":               dialect.DataAccessModifiesData,
		"DataAccessReadOnly":                   dialect.DataAccessReadOnly,
		"DataAccessUnknown":                    dialect.DataAccessUnknown,
		"Domain":                               dialect.Domain{},
		"Enum":                                 dialect.Enum{},
		"FieldDeclaration":                     dialect.FieldDeclaration{},
		"Function":                             dialect.Function{},
		"FunctionArgument":                     dialect.FunctionArgument{},
		"FunctionDataAccess":                   dialect.FunctionDataAccess(0),
		"FunctionNullableBehaviour":            dialect.FunctionNullableBehaviour(0),
		"FunctionNullableCalledOnNull":         dialect.FunctionNullableCalledOnNull,
		"FunctionNullableNeverNull":            dialect.FunctionNullableNeverNull,
		"FunctionNullableNoFiniteValues":       dialect.FunctionNullableNoFiniteValues,
		"FunctionNullableNoValues":             dialect.FunctionNullableNoValues,
		"FunctionNullableNullWhenArgumentNull": dialect.FunctionNullableNullWhenArgumentNull,
		"FunctionNullableNullWithoutArgument":  dialect.FunctionNullableNullWithoutArgument,
		"FunctionNullableReturnsNullOnNull":    dialect.FunctionNullableReturnsNullOnNull,
		"FunctionOption":                       dialect.FunctionOption(nil),
		"GeneratedKindNone":                    dialect.GeneratedKindNone,
		"GeneratedKindStored":                  dialect.GeneratedKindStored,
		"GeneratedKindVirtual":                 dialect.GeneratedKindVirtual,
		"HoldsJSON":                            dialect.HoldsJSON,
		"IdentifierCase":                       dialect.IdentifierCase{},
		"IdentifierFolding":                    dialect.IdentifierFolding(0),
		"IdentifierFoldingLower":               dialect.IdentifierFoldingLower,
		"IdentifierFoldingNone":                dialect.IdentifierFoldingNone,
		"IdentifierFoldingUpper":               dialect.IdentifierFoldingUpper,
		"Index":                                dialect.Index{},
		"MaterializedViewRowType":              dialect.MaterializedViewRowType,
		"MaxArrayDimensions":                   dialect.MaxArrayDimensions,
		"NetworkKind":                          dialect.NetworkKind(0),
		"NetworkKindAddress":                   dialect.NetworkKindAddress,
		"NetworkKindHardware":                  dialect.NetworkKindHardware,
		"NetworkKindNone":                      dialect.NetworkKindNone,
		"NetworkKindPrefix":                    dialect.NetworkKindPrefix,
		"NewFloatType":                         dialect.NewFloatType,
		"NewFunction":                          dialect.NewFunction,
		"NewIntegerType":                       dialect.NewIntegerType,
		"NewNetworkType":                       dialect.NewNetworkType,
		"NewTemporalType":                      dialect.NewTemporalType,
		"ParameterContext":                     dialect.ParameterContext(0),
		"ParameterContextAssignment":           dialect.ParameterContextAssignment,
		"ParameterContextBetween":              dialect.ParameterContextBetween,
		"ParameterContextCast":                 dialect.ParameterContextCast,
		"ParameterContextComparison":           dialect.ParameterContextComparison,
		"ParameterContextFunctionArgument":     dialect.ParameterContextFunctionArgument,
		"ParameterContextInList":               dialect.ParameterContextInList,
		"ParameterContextLike":                 dialect.ParameterContextLike,
		"ParameterContextLimit":                dialect.ParameterContextLimit,
		"ParameterContextOffset":               dialect.ParameterContextOffset,
		"ParameterContextUnknown":              dialect.ParameterContextUnknown,
		"ParameterDirectiveNone":               dialect.ParameterDirectiveNone,
		"ParameterDirectiveParam":              dialect.ParameterDirectiveParam,
		"ParameterDirectiveSortable":           dialect.ParameterDirectiveSortable,
		"QueryCommandAsyncExec":                dialect.QueryCommandAsyncExec,
		"QueryCommandBatch":                    dialect.QueryCommandBatch,
		"QueryCommandCopyFrom":                 dialect.QueryCommandCopyFrom,
		"QueryCommandExec":                     dialect.QueryCommandExec,
		"QueryCommandExecResult":               dialect.QueryCommandExecResult,
		"QueryCommandExecRows":                 dialect.QueryCommandExecRows,
		"QueryCommandMany":                     dialect.QueryCommandMany,
		"QueryCommandOne":                      dialect.QueryCommandOne,
		"QueryCommandStream":                   dialect.QueryCommandStream,
		"RowQuantifierAll":                     dialect.RowQuantifierAll,
		"RowQuantifierDistinct":                dialect.RowQuantifierDistinct,
		"RowQuantifierDistinctOn":              dialect.RowQuantifierDistinctOn,
		"RowQuantifierNone":                    dialect.RowQuantifierNone,
		"RowTypeRelations":                     dialect.RowTypeRelations(0),
		"SegmentColumn":                        dialect.SegmentColumn,
		"SegmentFilter":                        dialect.SegmentFilter,
		"SegmentList":                          dialect.SegmentList,
		"SegmentListNullTest":                  dialect.SegmentListNullTest,
		"SegmentNativeJSON":                    dialect.SegmentNativeJSON,
		"SegmentOrderBy":                       dialect.SegmentOrderBy,
		"SegmentPagination":                    dialect.SegmentPagination,
		"SegmentParameter":                     dialect.SegmentParameter,
		"SegmentStar":                          dialect.SegmentStar,
		"SegmentText":                          dialect.SegmentText,
		"SegmentValuesRow":                     dialect.SegmentValuesRow,
		"SegmentWrap":                          dialect.SegmentWrap,
		"Sequence":                             dialect.Sequence{},
		"StarColumn":                           dialect.StarColumn{},
		"StructField":                          dialect.StructField{},
		"TableRowType":                         dialect.TableRowType,
		"TemporalKindNone":                     dialect.TemporalKindNone,
		"TypeTooDeep":                          dialect.TypeTooDeep,
		"UnionMember":                          dialect.UnionMember{},
		"View":                                 dialect.View{},
		"ViewKind":                             dialect.ViewKind(0),
		"ViewMaterialized":                     dialect.ViewMaterialized,
		"ViewOrdinary":                         dialect.ViewOrdinary,
		"ViewRowType":                          dialect.ViewRowType,
		"WithAggregate":                        dialect.WithAggregate,
		"WithFunctionName":                     dialect.WithFunctionName,
		"WithMinArguments":                     dialect.WithMinArguments,
		"WithNullingArgument":                  dialect.WithNullingArgument,
		"WithReturnTypeFromArgument":           dialect.WithReturnTypeFromArgument,
		"WithReturnsSet":                       dialect.WithReturnsSet,
		"WithVariadic":                         dialect.WithVariadic,
	}

	apitest.Check(t, surface, "facade_test.golden.yaml")
}

func TestDialectFacadeForwards(t *testing.T) {
	t.Parallel()

	apitest.CheckForwarding(t, apitest.Forwarding{
		"HoldsJSON":                  {Facade: dialect.HoldsJSON, Model: sqlmodel.HoldsJSON},
		"NewColumn":                  {Facade: dialect.NewColumn, Model: sqlmodel.NewColumn},
		"NewFloatType":               {Facade: dialect.NewFloatType, Model: sqlmodel.NewFloatType},
		"NewFunction":                {Facade: dialect.NewFunction, Model: sqlmodel.NewFunction},
		"NewIntegerType":             {Facade: dialect.NewIntegerType, Model: sqlmodel.NewIntegerType},
		"NewNetworkType":             {Facade: dialect.NewNetworkType, Model: sqlmodel.NewNetworkType},
		"NewSQLType":                 {Facade: dialect.NewSQLType, Model: sqlmodel.NewSQLType},
		"NewTemporalType":            {Facade: dialect.NewTemporalType, Model: sqlmodel.NewTemporalType},
		"ServerVersionPattern":       {Facade: dialect.ServerVersionPattern, Model: dialectport.ServerVersionPattern},
		"TypeTooDeep":                {Facade: dialect.TypeTooDeep, Model: sqlmodel.TypeTooDeep},
		"WithAggregate":              {Facade: dialect.WithAggregate, Model: sqlmodel.WithAggregate},
		"WithFunctionName":           {Facade: dialect.WithFunctionName, Model: sqlmodel.WithFunctionName},
		"WithMinArguments":           {Facade: dialect.WithMinArguments, Model: sqlmodel.WithMinArguments},
		"WithNullingArgument":        {Facade: dialect.WithNullingArgument, Model: sqlmodel.WithNullingArgument},
		"WithReturnTypeFromArgument": {Facade: dialect.WithReturnTypeFromArgument, Model: sqlmodel.WithReturnTypeFromArgument},
		"WithReturnsSet":             {Facade: dialect.WithReturnsSet, Model: sqlmodel.WithReturnsSet},
		"WithVariadic":               {Facade: dialect.WithVariadic, Model: sqlmodel.WithVariadic},
	})
}
