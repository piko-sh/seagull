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

package mysql

import (
	"fmt"
	"strings"
)

const (
	// maxDisplayWidth is the widest display width an integer type takes.
	maxDisplayWidth = 255

	// maxFixedLength is the longest CHAR or BINARY.
	maxFixedLength = 255

	// maxVaryingLength is the longest VARCHAR or VARBINARY any character set allows. A
	// multi-byte character set or the row size limits it further.
	maxVaryingLength = 65535

	// maxDecimalPrecision is the most digits DECIMAL holds.
	maxDecimalPrecision = 65

	// maxDecimalScale is the largest scale MySQL's DECIMAL takes.
	maxDecimalScale = 30

	// maxFloatDigits is the most digits FLOAT(M, D) or DOUBLE(M, D) takes.
	maxFloatDigits = 255

	// maxFloatScale is the largest scale FLOAT(M, D) or DOUBLE(M, D) takes.
	maxFloatScale = 30

	// maxFractionalSeconds is the most fractional second digits a temporal type keeps.
	maxFractionalSeconds = 6

	// yearWidth is the only display width MySQL's YEAR takes.
	yearWidth = 4
)

// modifierFamily groups the types that share the rules for their modifiers.
type modifierFamily int

const (
	// familyUnchecked holds the types whose modifiers are not checked.
	familyUnchecked modifierFamily = iota

	// familyInteger holds the integer types, which take a display width.
	familyInteger

	// familyFloat holds FLOAT, which takes a precision in bits or a digit count and scale.
	familyFloat

	// familyDouble holds DOUBLE and its synonyms, which take a digit count and scale.
	familyDouble

	// familyDecimal holds DECIMAL and its synonyms, which take a precision and scale.
	familyDecimal

	// familyFixedLength holds CHAR and BINARY.
	familyFixedLength

	// familyVaryingLength holds VARCHAR and VARBINARY.
	familyVaryingLength

	// familyFractionalSeconds holds TIME, DATETIME and TIMESTAMP.
	familyFractionalSeconds

	// familyBit holds BIT, which takes a number of bits.
	familyBit

	// familyYear holds YEAR, which takes a display width.
	familyYear
)

// typeModifierFamilies maps each lower-cased type name whose modifiers are checked to its
// family.
var typeModifierFamilies = map[string]modifierFamily{
	"tinyint": familyInteger, "smallint": familyInteger, "mediumint": familyInteger, "middleint": familyInteger,
	"int": familyInteger, "integer": familyInteger, "bigint": familyInteger, "int1": familyInteger,
	"int2": familyInteger, "int3": familyInteger, "int4": familyInteger, "int8": familyInteger,
	"float": familyFloat, "float4": familyFloat,
	"double": familyDouble, "double precision": familyDouble, "real": familyDouble, "float8": familyDouble,
	"decimal": familyDecimal, "dec": familyDecimal, "numeric": familyDecimal, "fixed": familyDecimal,
	"char": familyFixedLength, "binary": familyFixedLength,
	"varchar": familyVaryingLength, "varbinary": familyVaryingLength,
	"time": familyFractionalSeconds, "datetime": familyFractionalSeconds, "timestamp": familyFractionalSeconds,
	"bit":  familyBit,
	"year": familyYear,
}

// TypeModifierRanges holds the limits on type modifiers where a flavour differs from
// MySQL. The zero value is MySQL's.
type TypeModifierRanges struct {
	// DecimalScale is the largest scale DECIMAL takes, or zero for MySQL's 30.
	DecimalScale int

	// ZeroBits records that BIT(0) is taken, where MySQL refuses it.
	ZeroBits bool

	// AnyYearWidth records that YEAR takes any display width, where MySQL takes only 4.
	AnyYearWidth bool

	// CastFloatPrecisionRefused records that a conversion to FLOAT takes no modifiers.
	CastFloatPrecisionRefused bool
}

// WithTypeModifierRanges sets the limits on type modifiers where a flavour differs from
// MySQL, such as MariaDB's larger DECIMAL scale.
//
// Takes ranges (TypeModifierRanges) which are the flavour's limits.
//
// Returns Option which applies the limits.
func WithTypeModifierRanges(ranges TypeModifierRanges) Option {
	return func(configured *settings) {
		configured.TypeModifierRanges = ranges
	}
}

// decimalScale returns the largest scale DECIMAL takes.
//
// Returns int which is the flavour's limit, or MySQL's.
func (ranges TypeModifierRanges) decimalScale() int {
	if ranges.DecimalScale > 0 {
		return ranges.DecimalScale
	}
	return maxDecimalScale
}

// columnModifierRefusal says why the engine refuses a column type's modifiers.
//
// Takes lowered (string) which is the lower-cased type name, without UNSIGNED.
// Takes modifiers ([]int) which are the type's modifiers.
// Takes ranges (TypeModifierRanges) which are the flavour's limits.
//
// Returns string which is the reason, or empty when the engine takes them.
func columnModifierRefusal(lowered string, modifiers []int, ranges TypeModifierRanges) string {
	family := typeModifierFamilies[lowered]
	if len(modifiers) == 0 || family == familyUnchecked {
		return ""
	}
	name := strings.ToUpper(lowered)
	if len(modifiers) > 1 && family != familyFloat && family != familyDouble && family != familyDecimal {
		return name + " takes one modifier"
	}
	switch family {
	case familyInteger:
		return atMost(name, "a display width", modifiers[0], maxDisplayWidth)
	case familyFloat:
		return floatModifierRefusal(name, modifiers)
	case familyDouble:
		if len(modifiers) == 1 {
			return name + " takes two modifiers or none"
		}
		return scaledModifierRefusal(name, modifiers, maxFloatDigits, maxFloatScale)
	case familyDecimal:
		return scaledModifierRefusal(name, modifiers, maxDecimalPrecision, ranges.decimalScale())
	case familyFixedLength:
		return atMost(name, "a length", modifiers[0], maxFixedLength)
	case familyVaryingLength:
		return atMost(name, "a length", modifiers[0], maxVaryingLength)
	case familyFractionalSeconds:
		return atMost(name, "a fractional seconds precision", modifiers[0], maxFractionalSeconds)
	case familyBit:
		return bitModifierRefusal(modifiers[0], ranges)
	default:
		return yearModifierRefusal(modifiers[0], ranges)
	}
}

// castModifierRefusal says why the engine refuses the modifiers of a CAST or CONVERT
// target. Only the precision and scale of a number and the fractional seconds of a time
// are checked, as a conversion to CHAR or BINARY takes any length.
//
// Takes lowered (string) which is the lower-cased target type.
// Takes modifiers ([]int) which are the target's modifiers.
// Takes ranges (TypeModifierRanges) which are the flavour's limits.
//
// Returns string which is the reason, or empty when the engine takes them.
func castModifierRefusal(lowered string, modifiers []int, ranges TypeModifierRanges) string {
	family := typeModifierFamilies[lowered]
	switch {
	case len(modifiers) == 0:
		return ""
	case family == familyFloat && ranges.CastFloatPrecisionRefused:
		return "a conversion to " + strings.ToUpper(lowered) + " takes no precision"
	case family == familyFloat && len(modifiers) > 1:
		return "a conversion to " + strings.ToUpper(lowered) + " takes one modifier"
	case family == familyFloat, family == familyDecimal, family == familyFractionalSeconds:
		return columnModifierRefusal(lowered, modifiers, ranges)
	default:
		return ""
	}
}

// floatModifierRefusal says why the engine refuses FLOAT(p) or FLOAT(M, D).
//
// Takes name (string) which is the upper-cased type name.
// Takes modifiers ([]int) which are one or two modifiers.
//
// Returns string which is the reason, or empty.
func floatModifierRefusal(name string, modifiers []int) string {
	if len(modifiers) == 1 {
		if modifiers[0] > maxDoublePrecision {
			return floatPrecisionRefusal
		}
		return ""
	}
	return scaledModifierRefusal(name, modifiers, maxFloatDigits, maxFloatScale)
}

// scaledModifierRefusal says why the engine refuses a precision and an optional scale.
//
// Takes name (string) which is the upper-cased type name.
// Takes modifiers ([]int) which are the precision and, when given, the scale.
// Takes precision (int) which is the largest precision.
// Takes scale (int) which is the largest scale.
//
// Returns string which is the reason, or empty.
func scaledModifierRefusal(name string, modifiers []int, precision, scale int) string {
	if refusal := atMost(name, "a precision", modifiers[0], precision); refusal != "" {
		return refusal
	}
	if len(modifiers) == 1 {
		return ""
	}
	if refusal := atMost(name, "a scale", modifiers[1], scale); refusal != "" {
		return refusal
	}
	if modifiers[1] > modifiers[0] {
		return name + " takes a scale no larger than its precision"
	}
	return ""
}

// bitModifierRefusal says why the engine refuses BIT(n).
//
// Takes bits (int) which is n.
// Takes ranges (TypeModifierRanges) which say whether BIT(0) is taken.
//
// Returns string which is the reason, or empty.
func bitModifierRefusal(bits int, ranges TypeModifierRanges) string {
	if bits == 0 && !ranges.ZeroBits {
		return "BIT takes at least 1 bit"
	}
	return atMost("BIT", "a width", bits, widthBigint)
}

// yearModifierRefusal says why the engine refuses YEAR(n).
//
// Takes width (int) which is n.
// Takes ranges (TypeModifierRanges) which say whether any width is taken.
//
// Returns string which is the reason, or empty.
func yearModifierRefusal(width int, ranges TypeModifierRanges) string {
	if width == yearWidth || ranges.AnyYearWidth {
		return ""
	}
	return fmt.Sprintf("YEAR takes only a display width of %d", yearWidth)
}

// atMost reports a type modifier above its allowed maximum.
//
// Takes name (string) which is the upper-cased type name.
// Takes modifier (string) which names the modifier, such as "a length".
// Takes value (int) which is the modifier given.
// Takes limit (int) which sets the maximum modifier.
//
// Returns string which is the reason, or empty when value is within the limit.
func atMost(name, modifier string, value, limit int) string {
	if value <= limit {
		return ""
	}
	return fmt.Sprintf("%s takes %s of at most %d", name, modifier, limit)
}
