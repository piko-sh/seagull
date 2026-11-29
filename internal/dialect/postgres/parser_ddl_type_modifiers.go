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

package postgres

import (
	"fmt"
	"strconv"

	"seagull.sh/seagull/internal/dialect/dialectkit"
)

const (
	// maxPostgresLength is the longest length PostgreSQL gives a character type.
	maxPostgresLength = 10485760

	// maxPostgresBitLength is the longest length PostgreSQL gives a bit string type.
	maxPostgresBitLength = 83886080

	// maxPostgresNumericPrecision is the most digits PostgreSQL gives a numeric.
	maxPostgresNumericPrecision = 1000

	// maxFloatPrecision is the most bits of precision PostgreSQL gives float(p).
	maxFloatPrecision = 53

	// maxCockroachTimePrecision is the most fractional digits CockroachDB gives a time,
	// timestamp or interval. PostgreSQL reduces a larger precision to its own maximum.
	maxCockroachTimePrecision = 6
)

// modifierKind sorts the built-in types by the modifiers they take.
type modifierKind uint8

const (
	// modifiersNone is a type that takes no modifier, such as integer or text.
	modifiersNone modifierKind = iota + 1

	// modifiersLength is a character type that takes a length.
	modifiersLength

	// modifiersBits is a fixed-length bit string type that takes a length.
	modifiersBits

	// modifiersVaryingBits is a varying bit string type that takes a length.
	modifiersVaryingBits

	// modifiersNumeric is numeric, which takes a precision and a scale.
	modifiersNumeric

	// modifiersTime is a time, timestamp or interval type, which takes a precision.
	modifiersTime

	// modifiersFloat is float(p), which takes a precision in bits.
	modifiersFloat
)

// typeModifierKinds gives the modifiers each built-in type name takes. A type it does not
// list, such as one an extension adds, is left alone.
var typeModifierKinds = map[string]modifierKind{
	"varchar": modifiersLength, "character varying": modifiersLength, "char": modifiersLength,
	"character": modifiersLength, "bpchar": modifiersLength,
	"bit": modifiersBits, "varbit": modifiersVaryingBits, "bit varying": modifiersVaryingBits,
	"numeric": modifiersNumeric, "decimal": modifiersNumeric,
	"time": modifiersTime, "timetz": modifiersTime, "timestamp": modifiersTime, "timestamptz": modifiersTime,
	"interval": modifiersTime, "float": modifiersFloat,
	"int": modifiersNone, "integer": modifiersNone, "int2": modifiersNone, "int4": modifiersNone, "int8": modifiersNone,
	"smallint": modifiersNone, "bigint": modifiersNone, "serial": modifiersNone, "bigserial": modifiersNone,
	"smallserial": modifiersNone, "real": modifiersNone, "float4": modifiersNone, "float8": modifiersNone,
	"double precision": modifiersNone, "text": modifiersNone, "bool": modifiersNone, "boolean": modifiersNone,
	"date": modifiersNone, "uuid": modifiersNone, "json": modifiersNone, "jsonb": modifiersNone, "bytea": modifiersNone,
	"inet": modifiersNone, "cidr": modifiersNone, "money": modifiersNone,
}

// checkTypeModifiers rejects non-integer modifiers, extra modifiers and out-of-range
// values for built-in types.
//
// Takes name (string) which is the type's name, folded to lower case.
// Takes list ([]token) which are the tokens inside the modifier list's parentheses.
func (p *parser) checkTypeModifiers(name string, list []token) {
	kind, known := typeModifierKinds[name]
	if !known {
		return
	}
	values, problem := modifierValues(list)
	if problem == "" {
		problem = p.modifierProblem(name, kind, values)
	}
	if problem != "" && len(list) > 0 {
		_ = p.recordSyntaxError(dialectkit.NewParseError(list[0], problem))
	}
}

// modifierValues reads a modifier list as comma-separated integers, each optionally
// negative.
//
// Takes list ([]token) which are the tokens inside the list's parentheses.
//
// Returns []int which holds the values in order.
// Returns string which says what is wrong when an element is no integer, or is empty.
func modifierValues(list []token) ([]int, string) {
	var values []int
	negative, expectValue := false, true
	for _, current := range list {
		switch {
		case expectValue && current.Kind == tokenOperator && current.Value == "-" && !negative:
			negative = true
		case expectValue && current.Kind == tokenNumber:
			value, err := strconv.ParseInt(current.Value, 0, 64)
			if err != nil {
				return nil, fmt.Sprintf("type modifier %s is not an integer", current.Value)
			}
			if negative {
				value = -value
			}
			values = append(values, int(value))
			negative, expectValue = false, false
		case !expectValue && current.Kind == tokenComma:
			expectValue = true
		default:
			return nil, "a type modifier must be an integer"
		}
	}
	return values, ""
}

// modifierProblem checks a built-in type's modifiers against the engine's rules.
//
// Takes name (string) which is the type's name.
// Takes kind (modifierKind) which identifies the allowed modifiers.
// Takes values ([]int) which are the modifiers.
//
// Returns string which says what the engine refuses, or is empty.
func (p *parser) modifierProblem(name string, kind modifierKind, values []int) string {
	most := 1
	switch kind {
	case modifiersNone:
		most = 0
	case modifiersNumeric:
		most = 2
	default:
	}
	switch {
	case len(values) > most && most == 0:
		return fmt.Sprintf("type %s takes no modifier", name)
	case len(values) > most && most == 1:
		return fmt.Sprintf("type %s takes one modifier at most", name)
	case len(values) > most:
		return fmt.Sprintf("type %s takes two modifiers at most", name)
	case len(values) == 0:
		return ""
	case kind == modifiersNumeric:
		return p.numericModifierProblem(values)
	case values[0] < 0:
		return fmt.Sprintf("type %s takes no negative modifier", name)
	default:
		return p.lengthModifierProblem(name, kind, values[0])
	}
}

// lengthModifierProblem checks the one modifier of a character, bit string, time or float
// type.
//
// Takes name (string) which is the type's name.
// Takes kind (modifierKind) which identifies the allowed modifier.
// Takes value (int) which is the modifier, not negative.
//
// Returns string which says what the engine refuses, or is empty.
func (p *parser) lengthModifierProblem(name string, kind modifierKind, value int) string {
	switch kind {
	case modifiersLength, modifiersVaryingBits, modifiersBits:
		limit := maxPostgresLength
		if kind != modifiersLength {
			limit = maxPostgresBitLength
		}
		switch {
		case value < 1 && (!p.CockroachDBClauses || kind != modifiersBits):
			return fmt.Sprintf("length for type %s must be at least 1", name)
		case value > limit && !p.CockroachDBClauses:
			return fmt.Sprintf("length for type %s cannot exceed %d", name, limit)
		}
	case modifiersTime:
		if p.CockroachDBClauses && value > maxCockroachTimePrecision {
			return fmt.Sprintf("precision %d out of range", value)
		}
	case modifiersFloat:
		switch {
		case value < 1:
			return "precision for type float must be at least 1 bit"
		case value > maxFloatPrecision && !p.CockroachDBClauses:
			return "precision for type float must be less than 54 bits"
		}
	default:
	}
	return ""
}

// numericModifierProblem checks numeric's precision and scale. PostgreSQL takes a
// precision from 1 to 1000 and a scale from -1000 to 1000, and CockroachDB takes a scale
// from 0 to the precision.
//
// Takes values ([]int) which are the precision and, when given, the scale.
//
// Returns string which says what the engine refuses, or is empty.
func (p *parser) numericModifierProblem(values []int) string {
	precision := values[0]
	if p.CockroachDBClauses {
		switch {
		case precision < 0 || len(values) == 2 && values[1] < 0:
			return "type numeric takes no negative modifier"
		case len(values) == 2 && values[1] > precision:
			return fmt.Sprintf("scale (%d) must be between 0 and precision (%d)", values[1], precision)
		}
		return ""
	}
	switch {
	case precision < 1 || precision > maxPostgresNumericPrecision:
		return fmt.Sprintf("NUMERIC precision %d must be between 1 and %d", precision, maxPostgresNumericPrecision)
	case len(values) == 2 && (values[1] < -maxPostgresNumericPrecision || values[1] > maxPostgresNumericPrecision):
		return fmt.Sprintf("NUMERIC scale %d must be between -%d and %d", values[1], maxPostgresNumericPrecision,
			maxPostgresNumericPrecision)
	}
	return ""
}
