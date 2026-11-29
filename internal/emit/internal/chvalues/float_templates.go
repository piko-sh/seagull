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

package chvalues

import (
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/sqlmodel"
)

// FloatWrap returns the rule that rebuilds a float parameter, which the driver binds as
// its bits, in the SQL around its placeholder, for every float parameter of every query
// of the database/sql driver. It is nil when the dialect declares no bit types.
//
// Takes transport (FloatTransport) which names the native bit types.
//
// Returns *gogen.ParameterWrapRule which is the rule, or nil.
func FloatWrap(transport FloatTransport) *gogen.ParameterWrapRule {
	return floatWrap(transport, func(*sqlmodel.AnalysedQuery) bool { return false })
}

// NativeFloatWrap returns the rule that rebuilds a float parameter in SQL for the native
// ClickHouse driver, which keeps the values a columnar batch appends as they are. It is
// nil when the dialect declares no bit types.
//
// Takes transport (FloatTransport) which names the native bit types.
//
// Returns *gogen.ParameterWrapRule which is the rule, or nil.
func NativeFloatWrap(transport FloatTransport) *gogen.ParameterWrapRule {
	return floatWrap(transport, nativeFloatBatch)
}

// floatWrap returns the rule that rebuilds the float parameters of the queries a
// predicate does not keep.
//
// Takes transport (FloatTransport) which names the native bit types.
// Takes keeps (func(*sqlmodel.AnalysedQuery) bool) which reports a query left as it is.
//
// Returns *gogen.ParameterWrapRule which is the rule, or nil when the transport is off.
func floatWrap(transport FloatTransport, keeps func(*sqlmodel.AnalysedQuery) bool) *gogen.ParameterWrapRule {
	if !transport.Enabled() {
		return nil
	}
	return &gogen.ParameterWrapRule{
		Applies: func(query *sqlmodel.AnalysedQuery, parameter *sqlmodel.QueryParameter) bool {
			return !keeps(query) && holdsFloatValue(&parameter.SQLType)
		},
		Wrap: func(parameter *sqlmodel.QueryParameter, typeText string) emitkit.ParameterWrap {
			wire, affix := floatCast(parameter, typeText, transport)
			return emitkit.ParameterWrap{Affix: affix, TypeText: wire}
		},
	}
}

// nativeFloatBatch identifies queries that send values through the columnar protocol.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the original query template.
//
// Returns bool which preserves the direct native binary representation.
func nativeFloatBatch(query *sqlmodel.AnalysedQuery) bool {
	if query.Command == sqlmodel.QueryCommandCopyFrom {
		return true
	}
	if query.Command != sqlmodel.QueryCommandBatch {
		return false
	}
	_, columns := emitkit.RowColumns(query)
	return columns
}
