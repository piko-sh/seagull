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
	"maps"
	"strings"
	"unicode/utf8"

	"seagull.sh/seagull/internal/dialect/ast"
	"seagull.sh/seagull/internal/dialect/dialectkit"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// widthSmallint is the width in bits of smallint.
	widthSmallint = 16

	// widthInteger is the width in bits of integer, and of the unsigned object identifier
	// types.
	widthInteger = 32

	// widthBigint is the width in bits of bigint.
	widthBigint = 64

	// widthReal is the width in bits of real, a single-precision float.
	widthReal = 32

	// widthDouble is the width in bits of double precision.
	widthDouble = 64

	// maxWrittenTypeRunes is the longest type name written as SQL that the resolver reads as
	// a column type. A longer one is resolved as a bare name.
	maxWrittenTypeRunes = 1024

	// maxWrittenTypeTokens is the most tokens a type name written as SQL may hold for the
	// resolver to read it as a column type. One holding more is resolved as a bare name.
	maxWrittenTypeTokens = 64
)

var (
	// builtinTypeMap holds the Postgres builtin SQL types keyed by their canonical lowercase
	// spelling.
	builtinTypeMap = builtinTypes()
)

// builtinTypes builds the PostgreSQL builtin type catalogue.
//
// Returns map[string]sqlmodel.SQLType which maps each spelling to its normalised type.
func builtinTypes() map[string]sqlmodel.SQLType {
	types := dialectkit.BuiltinTypes([]dialectkit.BuiltinTypeGroup{
		{Type: dialectkit.Integers(widthSmallint, false), Names: [][]string{
			{"int2", "smallint", "smallserial", "serial2"},
		}},
		{Type: dialectkit.Integers(widthInteger, false), Names: [][]string{
			{"int4", "integer", "int", "serial", "serial4"},
		}},
		{Type: dialectkit.Integers(widthBigint, false), Names: [][]string{
			{"int8", "bigint", "bigserial", "serial8"},
		}},
		{Type: dialectkit.Floats(widthReal), Names: [][]string{{"float4", "real"}}},
		{Type: dialectkit.Floats(widthDouble), Names: [][]string{{"float8", "double precision", "float"}}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryDecimal), Names: [][]string{{"numeric", "decimal"}}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryBoolean), Names: [][]string{{"bool", "boolean"}}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryText), Names: [][]string{
			{"text"}, {"varchar", "character varying"}, {"char", "character", "bpchar"}, {"name"},
			{"citext"}, {"jsonpath"}, {"xml"}, {"tsquery"}, {"regtype"}, {"regclass"}, {"pg_lsn"},
		}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryBinary), Names: [][]string{{"bytea"}}},
		{Type: binaryFormType, Names: [][]string{{"bit"}, {"varbit", "bit varying"}, {"tsvector"}}},
		{Type: dialectkit.TemporalTypes(sqlmodel.TemporalKindTimestamp, false), Names: [][]string{
			{"timestamp", "timestamp without time zone"},
		}},
		{Type: dialectkit.TemporalTypes(sqlmodel.TemporalKindTimestamp, true), Names: [][]string{
			{"timestamptz", "timestamp with time zone"},
		}},
		{Type: dialectkit.TemporalTypes(sqlmodel.TemporalKindDate, false), Names: [][]string{{"date"}}},
		{Type: dialectkit.TemporalTypes(sqlmodel.TemporalKindTime, false), Names: [][]string{
			{"time", "time without time zone"},
		}},
		{Type: dialectkit.TemporalTypes(sqlmodel.TemporalKindTime, true), Names: [][]string{
			{"timetz", "time with time zone"},
		}},
		{Type: dialectkit.TemporalTypes(sqlmodel.TemporalKindInterval, false), Names: [][]string{{"interval"}}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryJSON), Names: [][]string{{"json"}, {"jsonb"}}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryUUID), Names: [][]string{{"uuid"}}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryGeometric), Names: [][]string{
			{"point"}, {"line"}, {"lseg"}, {"box"}, {"path"}, {"polygon"}, {"circle"},
		}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryRange), Names: [][]string{
			{"int4range"}, {"int8range"}, {"numrange"}, {"tsrange"}, {"tstzrange"}, {"daterange"},
			{"int4multirange"}, {"int8multirange"}, {"nummultirange"}, {"tsmultirange"},
			{"tstzmultirange"}, {"datemultirange"},
		}},
		{Type: dialectkit.Integers(widthInteger, true), Names: [][]string{{"oid"}}},
		{Type: dialectkit.Integers(widthBigint, true), Names: [][]string{{"xid8"}}},
		{Type: dialectkit.TypesOf(sqlmodel.TypeCategoryUnknown), Names: [][]string{{"void"}}},
	})
	types["inet"] = sqlmodel.NewNetworkType("inet", sqlmodel.NetworkKindPrefix)
	types["cidr"] = sqlmodel.NewNetworkType("cidr", sqlmodel.NetworkKindPrefix)
	types["macaddr"] = sqlmodel.NewNetworkType("macaddr", sqlmodel.NetworkKindHardware)
	types["macaddr8"] = sqlmodel.NewNetworkType("macaddr8", sqlmodel.NetworkKindHardware)
	types["money"] = moneyType()
	return types
}

// typeResolver resolves type names through the dialect's hooks, most recently added
// first, then its extra types, then the built-in PostgreSQL types. A nil typeResolver
// resolves through the built-in types alone.
type typeResolver struct {
	// extraTypes holds the extra type definitions keyed by lower-cased name.
	extraTypes map[string]sqlmodel.SQLType

	// hooks holds the type normaliser hooks in registration order.
	hooks dialectkit.NormaliserHooks
}

// newTypeResolver returns a typeResolver over the dialect's hooks and extra types.
//
// Takes hooks (dialectkit.NormaliserHooks) which are the hooks in registration order.
// Takes extraTypes (map[string]sqlmodel.SQLType) which are keyed by lower-cased name.
//
// Returns *typeResolver which resolves type names.
func newTypeResolver(hooks dialectkit.NormaliserHooks, extraTypes map[string]sqlmodel.SQLType) *typeResolver {
	return &typeResolver{extraTypes: extraTypes, hooks: hooks}
}

// normalise resolves a Postgres type name to its canonical SQLType.
//
// The name is read as one written outside a statement, as unquoted, so it matches a type
// whatever its letter case and an unknown type carries it in lower case. When no
// modifiers are passed, a name holding a double-quoted word or a modifier list, such as
// "Shapes"."Pair" or numeric(10, -2), is read as a column type is. A quoted word keeps
// its letters and names a built-in, extra or hooked type only when written in lower case,
// the hooks are asked with the name and the modifiers the list holds, and the list gives
// the type its modifiers.
//
// Takes name (string) which is the raw type spelling to resolve.
// Takes modifiers (...int) which provides precision, scale, or length modifiers applied
// to the resolved type.
//
// Returns sqlmodel.SQLType which describes the resolved type, or an unknown type carrying
// the name when nothing resolves it.
func (r *typeResolver) normalise(name string, modifiers ...int) sqlmodel.SQLType {
	written := strings.TrimSpace(name)
	quoted := strings.ContainsRune(written, '"')
	if len(modifiers) == 0 && quoted {
		if sqlType, read := r.normaliseWrittenType(written); read {
			return sqlType
		}
	}

	lowered := strings.ToLower(written)
	if resolved := r.fromHooks(lowered, modifiers); resolved != nil {
		return *resolved
	}

	if len(modifiers) == 0 && !quoted && strings.ContainsRune(written, '(') {
		if sqlType, read := r.normaliseWrittenType(written); read {
			return sqlType
		}
	}
	if lowered == "" {
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, "text")
	}

	if baseName, found := strings.CutSuffix(lowered, arraySubscriptSuffix); found {
		for strings.HasSuffix(baseName, arraySubscriptSuffix) {
			baseName = strings.TrimSuffix(baseName, arraySubscriptSuffix)
		}
		arrayType := sqlmodel.SQLType{}
		arrayType.Category = sqlmodel.TypeCategoryArray
		arrayType.EngineName = lowered
		arrayType.ElementType = new(r.normalise(baseName, modifiers...))
		return arrayType
	}

	if sqlType, found := r.lookup(lowered, modifiers); found {
		return sqlType
	}
	return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, lowered)
}

// resolveColumnName resolves a type spelling in a column declaration.
//
// A qualified local type must reach the catalogue under its original name. Unscoped
// extension types can resolve in any schema.
//
// Takes name (sqlmodel.TableName) which holds both parts of the written type name.
// Takes quoted (bool) which reports whether the type name was quoted.
// Takes modifiers ([]int) which holds any type modifiers from the declaration.
// Takes needsDescriptor (bool) which prevents a keyword alias from standing in for its
// qualified descriptor.
//
// Returns sqlmodel.SQLType which names the column type in its schema.
func (r *typeResolver) resolveColumnName(name sqlmodel.TableName, quoted bool, modifiers []int, needsDescriptor bool) sqlmodel.SQLType {
	sqlType := r.resolveName(name.Name, quoted, modifiers)
	if name.Schema == "" {
		return sqlType
	}
	if sqlType.Schema != name.Schema && (needsDescriptor || name.Schema != catalogueSchema) {
		if _, builtin := builtinTypeMap[name.Name]; needsDescriptor || builtin || sqlType.Schema != "" {
			sqlType = sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, name.Name)
		}
	}
	sqlType.Schema = name.Schema
	return sqlType
}

// resolveName resolves a type name as a statement's parser reads it, folded to lower case
// when it was written unquoted, and exactly as written when it was quoted.
//
// Unquoted names and quoted lower-case names are resolved through hooks, extra types and
// built-ins, and built-ins retain their canonical spelling. Quoted names containing
// upper-case letters bypass this lookup, because PostgreSQL distinguishes "Point" from
// point. Unresolved names retain their spelling so catalogue lookup can find quoted enums
// and composite types.
//
// Takes name (string) which is the type name as the parser read it.
// Takes quoted (bool) which is true when the name was written in double quotes.
// Takes modifiers ([]int) which are the type's modifiers.
//
// Returns sqlmodel.SQLType which is the resolved type, or an unknown type carrying name.
func (r *typeResolver) resolveName(name string, quoted bool, modifiers []int) sqlmodel.SQLType {
	lowered := strings.ToLower(name)
	if quoted && lowered != name {
		return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, name)
	}
	if resolved := r.fromHooks(lowered, modifiers); resolved != nil {
		return *resolved
	}
	if sqlType, found := r.lookup(lowered, modifiers); found {
		return sqlType
	}
	return sqlmodel.NewSQLType(sqlmodel.TypeCategoryUnknown, name)
}

// lookup finds a lower-cased type name among the extra types, then the built-in types,
// and applies modifiers to what it finds.
//
// Takes lowered (string) which is the lower-cased type name.
// Takes modifiers ([]int) which are the type's modifiers.
//
// Returns sqlmodel.SQLType which is the type found, with its modifiers applied.
// Returns bool which is false when neither the extra nor the built-in types hold it.
func (r *typeResolver) lookup(lowered string, modifiers []int) (sqlmodel.SQLType, bool) {
	if r != nil {
		if sqlType, exists := r.extraTypes[lowered]; exists {
			result := sqlType
			applyModifiers(&result, modifiers)
			return result, true
		}
	}

	if sqlType, exists := builtinTypeMap[lowered]; exists {
		result := sqlType
		applyModifiers(&result, modifiers)
		return result, true
	}

	return sqlmodel.SQLType{}, false
}

// normaliseWrittenType reads a type name written as SQL as a column type is read, as a
// possibly schema-qualified name whose quoted words keep their letters, its modifier list
// and its array brackets.
//
// An array is named by its element type's name followed by one [] for each pair of
// brackets, and holds elements of the type the name names.
//
// A name longer than maxWrittenTypeRunes, or holding more than maxWrittenTypeTokens
// tokens, is left unread.
//
// Takes written (string) which is the type name, without surrounding spaces.
//
// Returns sqlmodel.SQLType which is the type read.
// Returns bool which is false when the name is too long, does not tokenise, or is not one
// whole column type.
func (r *typeResolver) normaliseWrittenType(written string) (sqlmodel.SQLType, bool) {
	if utf8.RuneCountInString(written) > maxWrittenTypeRunes {
		return sqlmodel.SQLType{}, false
	}
	tokens, read := tokeniseWrittenType(written)
	if !read {
		return sqlmodel.SQLType{}, false
	}
	typeParser := newParser(tokens)
	sqlType, dimensions := typeParser.parseColumnTypeInner(r, nil)
	if typeParser.syntax.err != nil || !typeParser.AtEnd() {
		return sqlmodel.SQLType{}, false
	}
	if dimensions == 0 {
		return sqlType, true
	}
	arrayType := sqlmodel.SQLType{}
	arrayType.Category = sqlmodel.TypeCategoryArray
	arrayType.EngineName = sqlType.EngineName + strings.Repeat(arraySubscriptSuffix, dimensions)
	arrayType.ElementType = &sqlType
	return arrayType, true
}

// fromHooks consults the hooks, most recently added first.
//
// Takes lowered (string) which is the lower-cased type name.
// Takes modifiers ([]int) which are the type's modifiers.
//
// Returns *sqlmodel.SQLType which is the first non-nil hook result, or nil.
func (r *typeResolver) fromHooks(lowered string, modifiers []int) *sqlmodel.SQLType {
	if r == nil {
		return nil
	}
	return r.hooks.Resolve(lowered, modifiers)
}

// buildTypeCatalogue assembles a type catalogue from builtin and extra types.
//
// Takes extraTypes (map[string]sqlmodel.SQLType) which provides additional types layered
// over the builtins.
//
// Returns *ast.TypeCatalogue which holds the merged type map.
func buildTypeCatalogue(extraTypes map[string]sqlmodel.SQLType) *ast.TypeCatalogue {
	catalogue := &ast.TypeCatalogue{
		Types: make(map[string]sqlmodel.SQLType, len(builtinTypeMap)+len(extraTypes)),
	}
	maps.Copy(catalogue.Types, builtinTypeMap)
	maps.Copy(catalogue.Types, extraTypes)
	return catalogue
}

// applyModifiers writes precision, scale, or length modifiers onto sqlType.
//
// Takes sqlType (*sqlmodel.SQLType) which is the target type to mutate.
// Takes modifiers ([]int) which provides the modifier values in declaration order.
func applyModifiers(sqlType *sqlmodel.SQLType, modifiers []int) {
	if len(modifiers) == 0 {
		return
	}
	switch sqlType.Category {
	case sqlmodel.TypeCategoryDecimal:
		if len(modifiers) >= 1 {
			sqlType.Precision = new(modifiers[0])
		}
		if len(modifiers) >= 2 {
			sqlType.Scale = new(modifiers[1])
		}
	case sqlmodel.TypeCategoryText:
		if len(modifiers) >= 1 {
			sqlType.Length = new(modifiers[0])
		}
	case sqlmodel.TypeCategoryTemporal:
		if len(modifiers) >= 1 {
			sqlType.Precision = new(modifiers[0])
		}
	default:
	}
}

// binaryFormType returns a text type for bit, varbit or tsvector values whose binary
// representations pgx decodes only into its own types.
//
// Takes name (string) which is the type's engine name.
//
// Returns sqlmodel.SQLType which is the text type.
func binaryFormType(name string) sqlmodel.SQLType {
	text := sqlmodel.NewSQLType(sqlmodel.TypeCategoryText, name)
	text.BinaryForm = true
	return text
}

// moneyType returns the money type, an exact decimal holding an amount in the database's
// currency.
//
// Returns sqlmodel.SQLType which is the money type.
func moneyType() sqlmodel.SQLType {
	money := sqlmodel.NewSQLType(sqlmodel.TypeCategoryDecimal, "money")
	money.Monetary = true
	return money
}

// tokeniseWrittenType reads the tokens of a type name written as SQL, ending with the
// end-of-input token.
//
// Takes written (string) which is the type name.
//
// Returns []token which holds the tokens.
// Returns bool which is false when the name does not tokenise or holds more than
// maxWrittenTypeTokens tokens.
func tokeniseWrittenType(written string) ([]token, bool) {
	next := readStatementTokens(written, 0, len(written))
	var tokens []token
	for range maxWrittenTypeTokens + 1 {
		current, err := next()
		if err != nil {
			return nil, false
		}
		tokens = append(tokens, current)
		if current.Kind == tokenEOF {
			return tokens, true
		}
	}
	return nil, false
}
