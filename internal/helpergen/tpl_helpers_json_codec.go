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

// helpersJSONCodecTemplate generates internal/gogen/helpers/source/json_codec.go.
var helpersJSONCodecTemplate = Template{
	Declarations: helpersJSONCodecDeclarations,
	Path:         "internal/gogen/helpers/source/json_codec.go",
	Package:      "source",
	Imports: []string{
		"encoding/json",
		"reflect",
		"sync/atomic",
	},
	Ignored: false,
}

// helpersJSONCodecDeclarations builds the declarations of json_codec.go.
//
// Returns []ast.Decl which holds them in source order.
func helpersJSONCodecDeclarations() []ast.Decl {
	return []ast.Decl{
		helpersJSONCodecJSONCodec(),
		helpersJSONCodecSglJSONPretoucher(),
		helpersJSONCodecSglJSONCodecHolder(),
		helpersJSONCodecSglJSONCodecInUse(),
		helpersJSONCodecSglJSONDecodedTypes(),
		helpersJSONCodecSetJSONCodec(),
		helpersJSONCodecSglDefaultJSONMarshal(),
		helpersJSONCodecSglJSONMarshal(),
		helpersJSONCodecSglJSONUnmarshal(),
	}
}

// helpersJSONCodecJSONCodec builds the JSONCodec declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecJSONCodec() ast.Decl {
	return single(
		"type",
		named(
			"JSONCodec",
			"",
			iface(
				signatureField("Marshal", "func(value any) ([]byte, error)"),
				signatureField("Unmarshal", "func(data []byte, value any) error"),
			),
		),
	)
}

// helpersJSONCodecSglJSONPretoucher builds the sglJSONPretoucher declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecSglJSONPretoucher() ast.Decl {
	return single(
		"type",
		named(
			"sglJSONPretoucher",
			"",
			iface(signatureField("Pretouch", "func(target reflect.Type) error")),
		),
	)
}

// helpersJSONCodecSglJSONCodecHolder builds the sglJSONCodecHolder declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecSglJSONCodecHolder() ast.Decl {
	return single("type", named("sglJSONCodecHolder", "", structure(field("codec", id("JSONCodec")))))
}

// helpersJSONCodecSglJSONCodecInUse builds the sglJSONCodecInUse declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecSglJSONCodecInUse() ast.Decl {
	return single("var", value("sglJSONCodecInUse", typ("atomic.Pointer[sglJSONCodecHolder]")))
}

// helpersJSONCodecSglJSONDecodedTypes builds the sglJSONDecodedTypes declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecSglJSONDecodedTypes() ast.Decl {
	return directed(
		single(
			"var",
			value(
				"sglJSONDecodedTypes",
				nil,
				composite(typ("[]reflect.Type"), call(index(sel("reflect.TypeFor"), typ("[]string")))),
			),
		),
		"data jsonTypes",
	)
}

// helpersJSONCodecSetJSONCodec builds the SetJSONCodec declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecSetJSONCodec() ast.Decl {
	return function(
		"SetJSONCodec",
		"func(codec JSONCodec)",
		when(op(id("codec"), "==", id("nil")), do(calls("sglJSONCodecInUse.Store", id("nil"))), ret()),
		branch(
			define("pretoucher, ok", assert(id("codec"), id("sglJSONPretoucher"))),
			id("ok"),
			stmts(
				each(
					id("_"),
					id("target"),
					":=",
					id("sglJSONDecodedTypes"),
					set(id("_"), calls("pretoucher.Pretouch", id("target"))),
				),
			),
			nil,
		),
		do(
			calls(
				"sglJSONCodecInUse.Store",
				un("&", composite(id("sglJSONCodecHolder"), kv(id("codec"), id("codec")))),
			),
		),
	)
}

// helpersJSONCodecSglDefaultJSONMarshal builds the sglDefaultJSONMarshal declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecSglDefaultJSONMarshal() ast.Decl {
	return directed(
		single("var", value("sglDefaultJSONMarshal", nil, sel("json.Marshal"))),
		"inline defaultMarshal",
	)
}

// helpersJSONCodecSglJSONMarshal builds the sglJSONMarshal declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecSglJSONMarshal() ast.Decl {
	return function(
		"sglJSONMarshal",
		"func(value any) ([]byte, error)",
		branch(
			define("holder", calls("sglJSONCodecInUse.Load")),
			op(id("holder"), "!=", id("nil")),
			stmts(ret(calls("holder.codec.Marshal", id("value")))),
			nil,
		),
		ret(calls("sglDefaultJSONMarshal", id("value"))),
	)
}

// helpersJSONCodecSglJSONUnmarshal builds the sglJSONUnmarshal declaration.
//
// Returns ast.Decl which declares it.
func helpersJSONCodecSglJSONUnmarshal() ast.Decl {
	return function(
		"sglJSONUnmarshal",
		"func(data []byte, value any) error",
		branch(
			define("holder", calls("sglJSONCodecInUse.Load")),
			op(id("holder"), "!=", id("nil")),
			stmts(ret(calls("holder.codec.Unmarshal", id("data"), id("value")))),
			nil,
		),
		ret(calls("json.Unmarshal", id("data"), id("value"))),
	)
}
