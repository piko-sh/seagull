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

package helpergen

import (
	"go/ast"
)

// chvaluesClickhouseDocumentsSglClickHouseJSONLeaf builds the sglClickHouseJSONLeaf
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseDocumentsSglClickHouseJSONLeaf() ast.Decl {
	return function(
		"sglClickHouseJSONLeaf",
		"func(out []byte, value any) ([]byte, bool)",
		local(single("const", value("decimalBase", nil, num("10")))),
		chooseType(
			nil,
			define("v", assert(id("value"), nil)),
			match(exprs(id("nil")), ret(spread(calls("append", id("out"), str("null"))), id("true"))),
			match(
				exprs(id("string")),
				ret(calls("sglClickHouseJSONString", id("out"), id("v")), id("true")),
			),
			match(exprs(id("bool")), ret(calls("strconv.AppendBool", id("out"), id("v")), id("true"))),
			match(
				exprs(id("int64")),
				ret(calls("strconv.AppendInt", id("out"), id("v"), id("decimalBase")), id("true")),
			),
			match(
				exprs(id("int32")),
				ret(
					calls("strconv.AppendInt", id("out"), calls("int64", id("v")), id("decimalBase")),
					id("true"),
				),
			),
			match(
				exprs(id("int16")),
				ret(
					calls("strconv.AppendInt", id("out"), calls("int64", id("v")), id("decimalBase")),
					id("true"),
				),
			),
			match(
				exprs(id("int8")),
				ret(
					calls("strconv.AppendInt", id("out"), calls("int64", id("v")), id("decimalBase")),
					id("true"),
				),
			),
			match(
				exprs(id("uint64")),
				ret(calls("strconv.AppendUint", id("out"), id("v"), id("decimalBase")), id("true")),
			),
			match(
				exprs(id("uint32")),
				ret(
					calls("strconv.AppendUint", id("out"), calls("uint64", id("v")), id("decimalBase")),
					id("true"),
				),
			),
			match(
				exprs(id("uint16")),
				ret(
					calls("strconv.AppendUint", id("out"), calls("uint64", id("v")), id("decimalBase")),
					id("true"),
				),
			),
			match(
				exprs(id("uint8")),
				ret(
					calls("strconv.AppendUint", id("out"), calls("uint64", id("v")), id("decimalBase")),
					id("true"),
				),
			),
			match(
				exprs(id("float32"), id("float64")),
				define("text, err", calls("json.Marshal", id("v"))),
				ret(spread(calls("append", id("out"), id("text"))), op(id("err"), "==", id("nil"))),
			),
			match(nil, ret(id("nil"), id("false"))),
		),
	)
}
