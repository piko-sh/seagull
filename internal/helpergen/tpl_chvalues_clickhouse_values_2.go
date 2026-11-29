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

// chvaluesClickhouseValuesSglClickHouseResolve builds the sglClickHouseResolve
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseResolve() ast.Decl {
	return function(
		"sglClickHouseResolve",
		"func(value reflect.Value, shape sglClickHouseShape) sglClickHouseShape",
		when(op(sel("shape.kind"), "!=", char("'a'")), ret(id("shape"))),
		define(
			"unknown",
			composite(
				id("sglClickHouseShape"),
				kv(id("names"), id("nil")),
				kv(id("elements"), id("nil")),
				kv(id("digits"), un("-", num("1"))),
				kv(id("kind"), char("'a'")),
				kv(id("checked"), id("false")),
				kv(id("driverMap"), id("false")),
				kv(id("prepared"), id("false")),
			),
		),
		branch(
			define("_, moment", calls("sglClickHouseMoment", id("value"))),
			id("moment"),
			stmts(
				ret(
					composite(
						id("sglClickHouseShape"),
						kv(id("names"), id("nil")),
						kv(id("elements"), id("nil")),
						kv(id("digits"), un("-", num("1"))),
						kv(id("kind"), char("'t'")),
						kv(id("checked"), id("false")),
						kv(id("driverMap"), id("false")),
						kv(id("prepared"), id("false")),
					),
				),
			),
			nil,
		),
		when(
			calls("sglClickHouseIsNumber", id("value")),
			ret(
				composite(
					id("sglClickHouseShape"),
					kv(id("names"), id("nil")),
					kv(id("elements"), id("nil")),
					kv(id("digits"), un("-", num("1"))),
					kv(id("kind"), char("'n'")),
					kv(id("checked"), id("false")),
					kv(id("driverMap"), id("false")),
					kv(id("prepared"), id("false")),
				),
			),
		),
		when(
			calls("sglClickHouseHasText", id("value")),
			ret(
				composite(
					id("sglClickHouseShape"),
					kv(id("names"), id("nil")),
					kv(id("elements"), id("nil")),
					kv(id("digits"), un("-", num("1"))),
					kv(id("kind"), char("'q'")),
					kv(id("checked"), id("false")),
					kv(id("driverMap"), id("false")),
					kv(id("prepared"), id("false")),
				),
			),
		),
		choose(
			nil,
			calls("value.Kind"),
			match(
				exprs(sel("reflect.Slice"), sel("reflect.Array")),
				when(
					op(call(dot(call(dot(calls("value.Type"), "Elem")), "Kind")), "!=", sel("reflect.Uint8")),
					ret(
						composite(
							id("sglClickHouseShape"),
							kv(id("names"), id("nil")),
							kv(id("elements"), composite(typ("[]sglClickHouseShape"), id("unknown"))),
							kv(id("digits"), un("-", num("1"))),
							kv(id("kind"), char("'['")),
							kv(id("checked"), id("false")),
							kv(id("driverMap"), id("false")),
							kv(id("prepared"), id("false")),
						),
					),
				),
			),
			match(
				exprs(sel("reflect.Map")),
				ret(
					composite(
						id("sglClickHouseShape"),
						kv(id("names"), id("nil")),
						kv(id("elements"), composite(typ("[]sglClickHouseShape"), id("unknown"), id("unknown"))),
						kv(id("digits"), un("-", num("1"))),
						kv(id("kind"), char("'{'")),
						kv(id("checked"), id("false")),
						kv(id("driverMap"), id("false")),
						kv(id("prepared"), id("false")),
					),
				),
			),
			match(
				exprs(sel("reflect.Struct")),
				define("fields", calls("make", typ("[]sglClickHouseShape"), calls("value.NumField"))),
				each(id("index"), nil, ":=", id("fields"), set(index(id("fields"), id("index")), id("unknown"))),
				ret(
					composite(
						id("sglClickHouseShape"),
						kv(id("names"), id("nil")),
						kv(id("elements"), id("fields")),
						kv(id("digits"), un("-", num("1"))),
						kv(id("kind"), char("'('")),
						kv(id("checked"), id("false")),
						kv(id("driverMap"), id("false")),
						kv(id("prepared"), id("false")),
					),
				),
			),
		),
		ret(
			composite(
				id("sglClickHouseShape"),
				kv(id("names"), id("nil")),
				kv(id("elements"), id("nil")),
				kv(id("digits"), un("-", num("1"))),
				kv(id("kind"), char("'q'")),
				kv(id("checked"), id("false")),
				kv(id("driverMap"), id("false")),
				kv(id("prepared"), id("false")),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseComposite builds the sglClickHouseComposite
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseComposite() ast.Decl {
	return function(
		"sglClickHouseComposite",
		"func(value reflect.Value, shape sglClickHouseShape, depth int) (string, error)",
		local(single("const", value("initialCapacity", nil, num("64")))),
		define(
			"text, err",
			calls(
				"sglClickHouseAppendComposite",
				calls("make", typ("[]byte"), num("0"), id("initialCapacity")),
				id("value"),
				id("shape"),
				id("depth"),
			),
		),
		ret(calls("string", id("text")), id("err")),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendComposite builds the
// sglClickHouseAppendComposite declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendComposite() ast.Decl {
	return function(
		"sglClickHouseAppendComposite",
		"func(text []byte, value reflect.Value, shape sglClickHouseShape, depth int) ([]byte, error)",
		when(
			op(id("depth"), ">=", id("sglClickHouseMaxDepth")),
			ret(
				id("nil"),
				calls(
					"fmt.Errorf",
					str("%w: it nests more than %d levels deep or refers to itself"),
					id("errSglClickHouseValue"),
					id("sglClickHouseMaxDepth"),
				),
			),
		),
		step(id("depth"), "++"),
		choose(
			nil,
			sel("shape.kind"),
			match(
				exprs(char("'['")),
				ret(calls("sglClickHouseAppendArray", id("text"), id("value"), id("shape"), id("depth"))),
			),
			match(
				exprs(char("'{'")),
				ret(calls("sglClickHouseAppendMap", id("text"), id("value"), id("shape"), id("depth"))),
			),
			match(
				nil,
				ret(calls("sglClickHouseAppendTuple", id("text"), id("value"), id("shape"), id("depth"))),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendArray builds the sglClickHouseAppendArray
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendArray() ast.Decl {
	return function(
		"sglClickHouseAppendArray",
		"func(text []byte, value reflect.Value, shape sglClickHouseShape, depth int) ([]byte, error)",
		when(
			op(
				op(calls("value.Kind"), "!=", sel("reflect.Slice")),
				"&&",
				op(calls("value.Kind"), "!=", sel("reflect.Array")),
			),
			ret(
				id("nil"),
				calls(
					"fmt.Errorf",
					str("%w: an array needs a slice or an array, not %s"),
					id("errSglClickHouseValue"),
					calls("value.Type"),
				),
			),
		),
		set(id("text"), calls("append", id("text"), char("'['"))),
		loop(
			define("index", num("0")),
			op(id("index"), "<", calls("value.Len")),
			step(id("index"), "++"),
			when(op(id("index"), ">", num("0")), set(id("text"), calls("append", id("text"), char("','")))),
			local(single("var", value("err", id("error")))),
			assign(
				exprs(id("text"), id("err")),
				"=",
				calls(
					"sglClickHouseAppendElement",
					id("text"),
					calls("value.Index", id("index")),
					index(sel("shape.elements"), num("0")),
					id("depth"),
				),
			),
			when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
		),
		ret(calls("append", id("text"), char("']'")), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendMap builds the sglClickHouseAppendMap
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendMap() ast.Decl {
	return function(
		"sglClickHouseAppendMap",
		"func(text []byte, value reflect.Value, shape sglClickHouseShape, depth int) ([]byte, error)",
		when(
			op(calls("value.Kind"), "!=", sel("reflect.Map")),
			ret(
				id("nil"),
				calls(
					"fmt.Errorf",
					str("%w: a map needs a Go map, not %s"),
					id("errSglClickHouseValue"),
					calls("value.Type"),
				),
			),
		),
		define("parts", calls("make", typ("[]string"), num("0"), calls("value.Len"))),
		define("entries", calls("value.MapRange")),
		loop(
			nil,
			calls("entries.Next"),
			nil,
			define(
				"part, err",
				calls(
					"sglClickHouseAppendElement",
					id("nil"),
					calls("entries.Key"),
					index(sel("shape.elements"), num("0")),
					id("depth"),
				),
			),
			when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
			set(id("part"), calls("append", id("part"), char("':'"))),
			assign(
				exprs(id("part"), id("err")),
				"=",
				calls(
					"sglClickHouseAppendElement",
					id("part"),
					calls("entries.Value"),
					index(sel("shape.elements"), num("1")),
					id("depth"),
				),
			),
			when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
			set(id("parts"), calls("append", id("parts"), calls("string", id("part")))),
		),
		do(calls("slices.Sort", id("parts"))),
		set(id("text"), calls("append", id("text"), char("'{'"))),
		each(
			id("index"),
			id("part"),
			":=",
			id("parts"),
			when(op(id("index"), ">", num("0")), set(id("text"), calls("append", id("text"), char("','")))),
			set(id("text"), spread(calls("append", id("text"), id("part")))),
		),
		ret(calls("append", id("text"), char("'}'")), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseAppendTuple builds the sglClickHouseAppendTuple
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAppendTuple() ast.Decl {
	return function(
		"sglClickHouseAppendTuple",
		"func(text []byte, value reflect.Value, shape sglClickHouseShape, depth int) ([]byte, error)",
		define("elements, err", calls("sglClickHouseTupleElements", id("value"), id("shape"))),
		when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
		set(id("text"), calls("append", id("text"), char("'('"))),
		each(
			id("index"),
			id("element"),
			":=",
			id("elements"),
			when(
				op(id("index"), ">", num("0")),
				set(id("text"), spread(calls("append", id("text"), str(", ")))),
			),
			assign(
				exprs(id("text"), id("err")),
				"=",
				calls(
					"sglClickHouseAppendElement",
					id("text"),
					id("element"),
					index(sel("shape.elements"), id("index")),
					id("depth"),
				),
			),
			when(op(id("err"), "!=", id("nil")), ret(id("nil"), id("err"))),
		),
		ret(calls("append", id("text"), char("')'")), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseTupleElements builds the
// sglClickHouseTupleElements declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseTupleElements() ast.Decl {
	return function(
		"sglClickHouseTupleElements",
		"func(value reflect.Value, shape sglClickHouseShape) ([]reflect.Value, error)",
		local(single("var", value("elements", typ("[]reflect.Value")))),
		choose(
			nil,
			calls("value.Kind"),
			match(
				exprs(sel("reflect.Struct")),
				each(
					id("index"),
					nil,
					":=",
					calls("value.NumField"),
					when(
						un("!", call(dot(call(dot(calls("value.Type"), "Field"), id("index")), "IsExported"))),
						ret(
							id("nil"),
							calls(
								"fmt.Errorf",
								str("%w: a tuple cannot be read from %s, which has unexported fields"),
								id("errSglClickHouseValue"),
								calls("value.Type"),
							),
						),
					),
					set(id("elements"), calls("append", id("elements"), calls("value.Field", id("index")))),
				),
			),
			match(
				exprs(sel("reflect.Map")),
				when(
					op(
						op(call(dot(call(dot(calls("value.Type"), "Key")), "Kind")), "!=", sel("reflect.String")),
						"||",
						calls("slices.Contains", sel("shape.names"), str("")),
					),
					ret(
						id("nil"),
						calls(
							"fmt.Errorf",
							str("%w: a tuple is read from a map only by field names"),
							id("errSglClickHouseValue"),
						),
					),
				),
				each(
					id("_"),
					id("name"),
					":=",
					sel("shape.names"),
					set(
						id("elements"),
						calls(
							"append",
							id("elements"),
							calls(
								"value.MapIndex",
								call(
									dot(calls("reflect.ValueOf", id("name")), "Convert"),
									call(dot(calls("value.Type"), "Key")),
								),
							),
						),
					),
				),
			),
			match(
				exprs(sel("reflect.Slice"), sel("reflect.Array")),
				each(
					id("index"),
					nil,
					":=",
					calls("value.Len"),
					set(id("elements"), calls("append", id("elements"), calls("value.Index", id("index")))),
				),
			),
			match(
				nil,
				ret(
					id("nil"),
					calls(
						"fmt.Errorf",
						str("%w: a tuple needs a struct, a map or a slice, not %s"),
						id("errSglClickHouseValue"),
						calls("value.Type"),
					),
				),
			),
		),
		when(
			op(calls("len", id("elements")), "!=", calls("len", sel("shape.elements"))),
			ret(
				id("nil"),
				calls(
					"fmt.Errorf",
					str("%w: the tuple has %d fields but the value holds %d"),
					id("errSglClickHouseValue"),
					calls("len", sel("shape.elements")),
					calls("len", id("elements")),
				),
			),
		),
		ret(id("elements"), id("nil")),
	)
}

// chvaluesClickhouseValuesSglClickHouseScalar builds the sglClickHouseScalar declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseScalar() ast.Decl {
	return function(
		"sglClickHouseScalar",
		"func(value reflect.Value, shape sglClickHouseShape) (string, error)",
		choose(
			nil,
			sel("shape.kind"),
			match(
				exprs(char("'f'"), char("'F'")),
				ret(calls("sglClickHouseFloatBits", id("value"), op(sel("shape.kind"), "==", char("'F'")))),
			),
			match(
				exprs(char("'4'"), char("'6'")),
				define(
					"address, isAddress, failure",
					calls("sglClickHouseAddress", id("value"), sel("shape.kind")),
				),
				when(
					op(id("failure"), "!=", str("")),
					ret(str(""), calls("fmt.Errorf", str("%w: %s"), id("errSglClickHouseValue"), id("failure"))),
				),
				when(id("isAddress"), ret(calls("address.String"), id("nil"))),
			),
		),
		branch(
			define("moment, ok", calls("sglClickHouseMoment", id("value"))),
			id("ok"),
			stmts(ret(calls("sglClickHouseTime", id("moment"), id("shape")))),
			nil,
		),
		when(
			id("sglClickHouseWritesDurations"),
			branch(
				define(
					"duration, isDuration",
					call(index(sel("reflect.TypeAssert"), sel("time.Duration")), id("value")),
				),
				op(id("isDuration"), "&&", op(sel("shape.kind"), "==", char("'q'"))),
				stmts(ret(calls("sglClickHouseDuration", id("duration")), id("nil"))),
				nil,
			),
		),
		when(
			op(op(sel("shape.kind"), "==", char("'n'")), "&&", calls("sglClickHouseIsNumber", id("value"))),
			ret(calls("sglClickHouseNumber", id("value")), id("nil")),
		),
		define("text, err", calls("sglClickHouseText", id("value"))),
		when(
			op(
				op(op(id("err"), "==", id("nil")), "&&", op(sel("shape.kind"), "==", char("'n'"))),
				"&&",
				un("!", calls("sglClickHouseIsNumberText", id("text"))),
			),
			set(
				id("err"),
				calls("fmt.Errorf", str("%w: %q is not a number"), id("errSglClickHouseValue"), id("text")),
			),
		),
		ret(id("text"), id("err")),
	)
}

// chvaluesClickhouseValuesSglClickHouseAddress builds the sglClickHouseAddress
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseAddress() ast.Decl {
	return function(
		"sglClickHouseAddress",
		"func(value reflect.Value, kind byte) (netip.Addr, bool, string)",
		local(single("var", value("address", typ("netip.Addr")))),
		choose(
			nil,
			calls("value.Type"),
			match(
				exprs(call(index(sel("reflect.TypeFor"), sel("netip.Addr")))),
				do(
					call(
						dot(call(dot(calls("reflect.ValueOf", un("&", id("address"))), "Elem")), "Set"),
						id("value"),
					),
				),
				when(
					un("!", calls("address.IsValid")),
					ret(id("address"), id("true"), str("the zero netip.Addr holds no address")),
				),
			),
			match(
				exprs(call(index(sel("reflect.TypeFor"), sel("net.IP")))),
				define("bytes", calls("value.Bytes")),
				when(
					op(calls("len", id("bytes")), "==", num("0")),
					ret(id("address"), id("true"), str("an empty net.IP holds no address")),
				),
				define("parsed, valid", calls("netip.AddrFromSlice", id("bytes"))),
				when(
					un("!", id("valid")),
					ret(
						id("address"),
						id("true"),
						calls(
							"fmt.Sprintf",
							str("a net.IP of %d bytes is not an IP address"),
							calls("len", id("bytes")),
						),
					),
				),
				set(id("address"), id("parsed")),
			),
			match(nil, ret(id("address"), id("false"), str(""))),
		),
		set(id("address"), calls("address.WithZone", str(""))),
		when(op(id("kind"), "!=", char("'4'")), ret(id("address"), id("true"), str(""))),
		when(
			op(calls("address.Is6"), "&&", un("!", calls("address.Is4In6"))),
			ret(
				id("address"),
				id("true"),
				op(calls("address.String"), "+", str(" is an IPv6 address, which an IPv4 value cannot hold")),
			),
		),
		ret(calls("address.Unmap"), id("true"), str("")),
	)
}

// chvaluesClickhouseValuesSglClickHouseMoment builds the sglClickHouseMoment declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseMoment() ast.Decl {
	return function(
		"sglClickHouseMoment",
		"func(value reflect.Value) (time.Time, bool)",
		ret(call(index(sel("reflect.TypeAssert"), sel("time.Time")), id("value"))),
	)
}

// chvaluesClickhouseValuesSglClickHouseTime builds the sglClickHouseTime declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseTime() ast.Decl {
	return function(
		"sglClickHouseTime",
		"func(moment time.Time, shape sglClickHouseShape) (string, error)",
		choose(
			nil,
			sel("shape.kind"),
			match(exprs(char("'d'")), ret(calls("moment.Format", str("2006-01-02")), id("nil"))),
			match(
				exprs(char("'t'")),
				define("epoch", calls("sglClickHouseEpoch", id("moment"), sel("shape.digits"))),
				when(
					calls("strings.HasPrefix", id("epoch"), str("-0.")),
					ret(
						str(""),
						calls(
							"fmt.Errorf",
							str("%w: %s is less than a second before 1970, and ClickHouse reads the Unix time %s as after 1970, so it cannot be sent faithfully"),
							nl(),
							id("errSglClickHouseValue"),
							call(dot(calls("moment.UTC"), "Format"), sel("time.RFC3339Nano")),
							id("epoch"),
						),
					),
				),
				ret(id("epoch"), id("nil")),
			),
			match(exprs(char("'q'")), ret(calls("moment.Format", sel("time.RFC3339Nano")), id("nil"))),
			match(
				nil,
				ret(
					str(""),
					calls(
						"fmt.Errorf",
						str("%w: a time.Time cannot be written as a number"),
						id("errSglClickHouseValue"),
					),
				),
			),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseDuration builds the sglClickHouseDuration
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseDuration() ast.Decl {
	return directed(
		function(
			"sglClickHouseDuration",
			"func(duration time.Duration) string",
			define("sign", str("")),
			when(op(id("duration"), "<", num("0")), set(id("sign"), str("-"))),
			define(
				"magnitude",
				closure(
					"func(part time.Duration) int64",
					when(op(id("part"), "<", num("0")), ret(un("-", calls("int64", id("part"))))),
					ret(calls("int64", id("part"))),
				),
			),
			define(
				"text",
				calls(
					"fmt.Sprintf",
					str("%s%d:%02d:%02d"),
					id("sign"),
					calls("magnitude", op(id("duration"), "/", sel("time.Hour"))),
					calls("magnitude", op(op(id("duration"), "%", sel("time.Hour")), "/", sel("time.Minute"))),
					nl(),
					calls("magnitude", op(op(id("duration"), "%", sel("time.Minute")), "/", sel("time.Second"))),
				),
			),
			branch(
				define("fraction", calls("magnitude", op(id("duration"), "%", sel("time.Second")))),
				op(id("fraction"), "!=", num("0")),
				stmts(
					assign(
						exprs(id("text")),
						"+=",
						calls("strings.TrimRight", calls("fmt.Sprintf", str(".%09d"), id("fraction")), str("0")),
					),
				),
				nil,
			),
			ret(id("text")),
		),
		"when durations",
	)
}

// chvaluesClickhouseValuesSglClickHouseEpoch builds the sglClickHouseEpoch declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseEpoch() ast.Decl {
	return function(
		"sglClickHouseEpoch",
		"func(moment time.Time, digits int) string",
		local(single("const", value("decimalBase", nil, num("10")))),
		define("nanoseconds", calls("int64", calls("moment.Nanosecond"))),
		when(
			op(id("digits"), "<", num("0")),
			set(id("digits"), id("sglClickHouseNanosecondDigits")),
			loop(
				nil,
				op(
					op(id("digits"), ">", num("0")),
					"&&",
					op(
						op(
							id("nanoseconds"),
							"%",
							calls(
								"int64",
								calls(
									"math.Pow10",
									op(
										op(id("sglClickHouseNanosecondDigits"), "-", id("digits")),
										"+",
										id("sglClickHouseDigitGroup"),
									),
								),
							),
						),
						"==",
						num("0"),
					),
				),
				nil,
				assign(exprs(id("digits")), "-=", id("sglClickHouseDigitGroup")),
			),
		),
		define("seconds", calls("moment.Unix")),
		when(
			op(id("digits"), "==", num("0")),
			ret(calls("strconv.FormatInt", id("seconds"), id("decimalBase"))),
		),
		define("scale", calls("int64", calls("math.Pow10", id("digits")))),
		define(
			"fraction",
			op(
				id("nanoseconds"),
				"/",
				calls("int64", calls("math.Pow10", op(id("sglClickHouseNanosecondDigits"), "-", id("digits")))),
			),
		),
		define("sign", str("")),
		when(
			op(id("seconds"), "<", num("0")),
			set(id("sign"), str("-")),
			set(id("seconds"), un("-", id("seconds"))),
			when(
				op(id("fraction"), ">", num("0")),
				step(id("seconds"), "--"),
				set(id("fraction"), op(id("scale"), "-", id("fraction"))),
			),
		),
		ret(
			calls("fmt.Sprintf", str("%s%d.%0*d"), id("sign"), id("seconds"), id("digits"), id("fraction")),
		),
	)
}

// chvaluesClickhouseValuesSglClickHouseIsNumber builds the sglClickHouseIsNumber
// declaration.
//
// Returns ast.Decl which declares it.
func chvaluesClickhouseValuesSglClickHouseIsNumber() ast.Decl {
	return function(
		"sglClickHouseIsNumber",
		"func(value reflect.Value) bool",
		choose(
			nil,
			calls("value.Kind"),
			match(
				exprs(
					sel("reflect.Bool"),
					sel("reflect.Int"),
					sel("reflect.Int8"),
					sel("reflect.Int16"),
					sel("reflect.Int32"),
					sel("reflect.Int64"),
					nl(),
					sel("reflect.Uint"),
					sel("reflect.Uint8"),
					sel("reflect.Uint16"),
					sel("reflect.Uint32"),
					sel("reflect.Uint64"),
					sel("reflect.Uintptr"),
					nl(),
					sel("reflect.Float32"),
					sel("reflect.Float64"),
				),
				ret(id("true")),
			),
		),
		ret(id("false")),
	)
}
