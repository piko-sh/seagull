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

// pgxNullPgxTemplate generates internal/emit/pgx/internal/source/null_pgx.go.
var pgxNullPgxTemplate = Template{
	Declarations: pgxNullPgxDeclarations,
	Path:         "internal/emit/pgx/internal/source/null_pgx.go",
	Package:      "source",
	Imports: []string{
		"database/sql/driver",
		"fmt",
		"math",
		"time",
		"github.com/jackc/pgx/v5/pgtype",
	},
	Ignored: true,
}

// pgxNullPgxDeclarations builds the declarations of null_pgx.go.
//
// Returns []ast.Decl which holds them in source order.
func pgxNullPgxDeclarations() []ast.Decl {
	return []ast.Decl{
		pgxNullPgxSglMicrosecondsPerDay(),
		pgxNullPgxNullScanText(),
		pgxNullPgxNullScanTimeText(),
		pgxNullPgxNullScanInt64(),
		pgxNullPgxNullScanFloat64(),
		pgxNullPgxNullScanBool(),
		pgxNullPgxNullScanTimestamptz(),
		pgxNullPgxNullScanTimestamp(),
		pgxNullPgxNullScanDate(),
		pgxNullPgxNullScanUUID(),
		pgxNullPgxNullScanNumeric(),
		pgxNullPgxNullScanInterval(),
		pgxNullPgxNullIntervalValue(),
		pgxNullPgxNullUUIDValue(),
		pgxNullPgxNullScanTime(),
		pgxNullPgxNullScanValue(),
	}
}

// pgxNullPgxSglMicrosecondsPerDay builds the sglMicrosecondsPerDay const group
// declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxSglMicrosecondsPerDay() ast.Decl {
	return group(
		"const",
		value(
			"sglMicrosecondsPerDay",
			nil,
			op(op(op(op(num("24"), "*", num("60")), "*", num("60")), "*", num("1000")), "*", num("1000")),
		),
		value("sglMicrosecondsPerMonth", nil, op(num("30"), "*", id("sglMicrosecondsPerDay"))),
	)
}

// pgxNullPgxNullScanText builds the Null.ScanText declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanText() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanText",
		"func(value pgtype.Text) error",
		when(un("!", sel("value.Valid")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
		chooseType(
			nil,
			define("target", assert(calls("any", un("&", sel("n.V"))), nil)),
			match(
				exprs(typ("*string")),
				assign(exprs(star(id("target")), sel("n.Valid")), "=", sel("value.String"), id("true")),
				ret(id("nil")),
			),
			match(exprs(typ("*time.Time")), ret(calls("n.scanTimeText", sel("value.String")))),
			match(
				exprs(typ("*time.Duration")),
				local(single("var", value("interval", typ("pgtype.Interval")))),
				branch(
					define("err", calls("interval.Scan", sel("value.String"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(id("err"))),
					nil,
				),
				ret(calls("n.ScanInterval", id("interval"))),
			),
			match(
				exprs(typ("*[16]byte")),
				local(single("var", value("uuid", typ("pgtype.UUID")))),
				branch(
					define("err", calls("uuid.Scan", sel("value.String"))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(id("err"))),
					nil,
				),
				ret(calls("n.ScanUUID", id("uuid"))),
			),
		),
		ret(calls("n.Scan", sel("value.String"))),
	)
}

// pgxNullPgxNullScanTimeText builds the Null.scanTimeText declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanTimeText() ast.Decl {
	return method(
		"n *Null[T]",
		"scanTimeText",
		"func(text string) error",
		local(single("var", value("instant", typ("pgtype.Timestamptz")))),
		when(op(calls("instant.Scan", id("text")), "==", id("nil")), ret(calls("n.ScanTimestamptz", id("instant")))),
		local(single("var", value("wall", typ("pgtype.Timestamp")))),
		when(op(calls("wall.Scan", id("text")), "==", id("nil")), ret(calls("n.ScanTimestamp", id("wall")))),
		local(single("var", value("day", typ("pgtype.Date")))),
		branch(
			define("err", calls("day.Scan", id("text"))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(id("err"))),
			nil,
		),
		ret(calls("n.ScanDate", id("day"))),
	)
}

// pgxNullPgxNullScanInt64 builds the Null.ScanInt64 declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanInt64() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanInt64",
		"func(value pgtype.Int8) error",
		when(un("!", sel("value.Valid")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
		chooseType(
			nil,
			define("target", assert(calls("any", un("&", sel("n.V"))), nil)),
			match(exprs(star(id("int64"))), set(star(id("target")), sel("value.Int64"))),
			match(
				exprs(star(id("int"))),
				when(
					op(
						op(sel("value.Int64"), "<", sel("math.MinInt")),
						"||",
						op(sel("value.Int64"), ">", sel("math.MaxInt")),
					),
					ret(calls("fmt.Errorf", str("sgl: %d overflows int"), sel("value.Int64"))),
				),
				set(star(id("target")), calls("int", sel("value.Int64"))),
			),
			match(
				exprs(star(id("int32"))),
				when(
					op(
						op(sel("value.Int64"), "<", sel("math.MinInt32")),
						"||",
						op(sel("value.Int64"), ">", sel("math.MaxInt32")),
					),
					ret(calls("fmt.Errorf", str("sgl: %d overflows int32"), sel("value.Int64"))),
				),
				set(star(id("target")), calls("int32", sel("value.Int64"))),
			),
			match(
				exprs(star(id("int16"))),
				when(
					op(
						op(sel("value.Int64"), "<", sel("math.MinInt16")),
						"||",
						op(sel("value.Int64"), ">", sel("math.MaxInt16")),
					),
					ret(calls("fmt.Errorf", str("sgl: %d overflows int16"), sel("value.Int64"))),
				),
				set(star(id("target")), calls("int16", sel("value.Int64"))),
			),
			match(nil, ret(calls("n.Scan", sel("value.Int64")))),
		),
		set(sel("n.Valid"), id("true")),
		ret(id("nil")),
	)
}

// pgxNullPgxNullScanFloat64 builds the Null.ScanFloat64 declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanFloat64() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanFloat64",
		"func(value pgtype.Float8) error",
		when(un("!", sel("value.Valid")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
		chooseType(
			nil,
			define("target", assert(calls("any", un("&", sel("n.V"))), nil)),
			match(exprs(star(id("float64"))), set(star(id("target")), sel("value.Float64"))),
			match(
				exprs(star(id("float32"))),
				when(
					op(
						op(calls("math.Abs", sel("value.Float64")), ">", sel("math.MaxFloat32")),
						"&&",
						un("!", calls("math.IsInf", sel("value.Float64"), num("0"))),
					),
					ret(calls("fmt.Errorf", str("sgl: %g overflows float32"), sel("value.Float64"))),
				),
				set(star(id("target")), calls("float32", sel("value.Float64"))),
			),
			match(nil, ret(calls("n.Scan", sel("value.Float64")))),
		),
		set(sel("n.Valid"), id("true")),
		ret(id("nil")),
	)
}

// pgxNullPgxNullScanBool builds the Null.ScanBool declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanBool() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanBool",
		"func(value pgtype.Bool) error",
		when(un("!", sel("value.Valid")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
		branch(
			define("target, ok", assert(calls("any", un("&", sel("n.V"))), typ("*bool"))),
			id("ok"),
			stmts(
				assign(exprs(star(id("target")), sel("n.Valid")), "=", sel("value.Bool"), id("true")),
				ret(id("nil")),
			),
			nil,
		),
		ret(calls("n.Scan", sel("value.Bool"))),
	)
}

// pgxNullPgxNullScanTimestamptz builds the Null.ScanTimestamptz declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanTimestamptz() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanTimestamptz",
		"func(value pgtype.Timestamptz) error",
		ret(
			calls(
				"n.scanTime",
				sel("value.Time"),
				sel("value.InfinityModifier"),
				sel("value.Valid"),
				id("value"),
			),
		),
	)
}

// pgxNullPgxNullScanTimestamp builds the Null.ScanTimestamp declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanTimestamp() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanTimestamp",
		"func(value pgtype.Timestamp) error",
		ret(
			calls(
				"n.scanTime",
				sel("value.Time"),
				sel("value.InfinityModifier"),
				sel("value.Valid"),
				id("value"),
			),
		),
	)
}

// pgxNullPgxNullScanDate builds the Null.ScanDate declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanDate() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanDate",
		"func(value pgtype.Date) error",
		ret(
			calls(
				"n.scanTime",
				sel("value.Time"),
				sel("value.InfinityModifier"),
				sel("value.Valid"),
				id("value"),
			),
		),
	)
}

// pgxNullPgxNullScanUUID builds the Null.ScanUUID declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanUUID() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanUUID",
		"func(value pgtype.UUID) error",
		when(un("!", sel("value.Valid")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
		branch(
			define("target, ok", assert(calls("any", un("&", sel("n.V"))), typ("*[16]byte"))),
			id("ok"),
			stmts(set(star(id("target")), sel("value.Bytes")), set(sel("n.Valid"), id("true")), ret(id("nil"))),
			nil,
		),
		branch(
			define(
				"target, ok",
				assert(
					calls("any", un("&", sel("n.V"))),
					typ("interface{ UnmarshalBinary(data []byte) error }"),
				),
			),
			id("ok"),
			stmts(
				branch(
					define("err", calls("target.UnmarshalBinary", slice(sel("value.Bytes"), nil, nil, nil))),
					op(id("err"), "!=", id("nil")),
					stmts(ret(calls("fmt.Errorf", str("sgl: reading a UUID: %w"), id("err")))),
					nil,
				),
				set(sel("n.Valid"), id("true")),
				ret(id("nil")),
			),
			nil,
		),
		ret(calls("n.scanValue", id("value"))),
	)
}

// pgxNullPgxNullScanNumeric builds the Null.ScanNumeric declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanNumeric() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanNumeric",
		"func(value pgtype.Numeric) error",
		when(un("!", sel("value.Valid")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
		ret(calls("n.scanValue", id("value"))),
	)
}

// pgxNullPgxNullScanInterval builds the Null.ScanInterval declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanInterval() ast.Decl {
	return method(
		"n *Null[T]",
		"ScanInterval",
		"func(value pgtype.Interval) error",
		when(un("!", sel("value.Valid")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
		branch(
			define("target, ok", assert(calls("any", un("&", sel("n.V"))), typ("*time.Duration"))),
			id("ok"),
			stmts(
				local(
					single(
						"const",
						value("largest", nil, op(sel("math.MaxInt64"), "/", calls("int64", sel("time.Microsecond")))),
					),
				),
				define(
					"approximate",
					wrap(op(
						op(
							op(calls("float64", sel("value.Months")), "*", id("sglMicrosecondsPerMonth")),
							"+",
							op(calls("float64", sel("value.Days")), "*", id("sglMicrosecondsPerDay")),
						),
						"+",
						calls("float64", sel("value.Microseconds")),
					)),
				),
				define(
					"microseconds",
					op(
						op(
							op(calls("int64", sel("value.Months")), "*", id("sglMicrosecondsPerMonth")),
							"+",
							op(calls("int64", sel("value.Days")), "*", id("sglMicrosecondsPerDay")),
						),
						"+",
						sel("value.Microseconds"),
					),
				),
				when(
					op(
						op(
							op(
								calls("math.Abs", id("approximate")),
								">",
								calls("float64", op(num("2"), "*", id("largest"))),
							),
							"||",
							op(id("microseconds"), ">", id("largest")),
						),
						"||",
						op(id("microseconds"), "<", un("-", id("largest"))),
					),
					ret(
						calls(
							"fmt.Errorf",
							str("sgl: the interval of %d months, %d days and %d microseconds overflows time.Duration"),
							nl(),
							sel("value.Months"),
							sel("value.Days"),
							sel("value.Microseconds"),
						),
					),
				),
				assign(
					exprs(star(id("target")), sel("n.Valid")),
					"=",
					op(calls("time.Duration", id("microseconds")), "*", sel("time.Microsecond")),
					id("true"),
				),
				ret(id("nil")),
			),
			nil,
		),
		ret(calls("n.scanValue", id("value"))),
	)
}

// pgxNullPgxNullIntervalValue builds the Null.IntervalValue declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullIntervalValue() ast.Decl {
	return method(
		"n Null[T]",
		"IntervalValue",
		"func() (pgtype.Interval, error)",
		when(un("!", sel("n.Valid")), ret(composite(typ("pgtype.Interval")), id("nil"))),
		branch(
			define("duration, ok", assert(calls("any", sel("n.V")), typ("time.Duration"))),
			id("ok"),
			stmts(
				ret(
					composite(
						typ("pgtype.Interval"),
						kv(id("Microseconds"), calls("int64", op(id("duration"), "/", sel("time.Microsecond")))),
						kv(id("Valid"), id("true")),
					),
					id("nil"),
				),
			),
			nil,
		),
		define("written, err", calls("n.Value")),
		when(op(id("err"), "!=", id("nil")), ret(composite(typ("pgtype.Interval")), id("err"))),
		local(single("var", value("interval", typ("pgtype.Interval")))),
		branch(
			define("err", calls("interval.Scan", id("written"))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(composite(typ("pgtype.Interval")), id("err"))),
			nil,
		),
		ret(id("interval"), id("nil")),
	)
}

// pgxNullPgxNullUUIDValue builds the Null.UUIDValue declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullUUIDValue() ast.Decl {
	return method(
		"n Null[T]",
		"UUIDValue",
		"func() (pgtype.UUID, error)",
		when(un("!", sel("n.Valid")), ret(composite(typ("pgtype.UUID")), id("nil"))),
		branch(
			define("bytes, ok", assert(calls("any", sel("n.V")), typ("[16]byte"))),
			id("ok"),
			stmts(ret(composite(typ("pgtype.UUID"), kv(id("Bytes"), id("bytes")), kv(id("Valid"), id("true"))), id("nil"))),
			nil,
		),
		define("written, err", calls("n.Value")),
		when(op(id("err"), "!=", id("nil")), ret(composite(typ("pgtype.UUID")), id("err"))),
		local(single("var", value("uuid", typ("pgtype.UUID")))),
		branch(
			define("err", calls("uuid.Scan", id("written"))),
			op(id("err"), "!=", id("nil")),
			stmts(ret(composite(typ("pgtype.UUID")), id("err"))),
			nil,
		),
		ret(id("uuid"), id("nil")),
	)
}

// pgxNullPgxNullScanTime builds the Null.scanTime declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanTime() ast.Decl {
	return method(
		"n *Null[T]",
		"scanTime",
		"func(at time.Time, infinity pgtype.InfinityModifier, valid bool, value driver.Valuer) error",
		when(un("!", id("valid")), set(star(id("n")), composite(typ("Null[T]"))), ret(id("nil"))),
		branch(
			define("target, ok", assert(calls("any", un("&", sel("n.V"))), typ("*time.Time"))),
			op(id("ok"), "&&", op(id("infinity"), "==", sel("pgtype.Finite"))),
			stmts(
				assign(exprs(star(id("target")), sel("n.Valid")), "=", id("at"), id("true")),
				ret(id("nil")),
			),
			nil,
		),
		ret(calls("n.scanValue", id("value"))),
	)
}

// pgxNullPgxNullScanValue builds the Null.scanValue declaration.
//
// Returns ast.Decl which declares it.
func pgxNullPgxNullScanValue() ast.Decl {
	return method(
		"n *Null[T]",
		"scanValue",
		"func(value driver.Valuer) error",
		define("converted, err", calls("value.Value")),
		when(op(id("err"), "!=", id("nil")), ret(id("err"))),
		ret(calls("n.Scan", id("converted"))),
	)
}
