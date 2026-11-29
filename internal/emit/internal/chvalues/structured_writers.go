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
	"go/token"
	"strings"

	"seagull.sh/seagull/internal/emit/internal/chvalues/source"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gogen/helpers"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

// elementWriter names a concrete local Go type and a function appending one value.
type elementWriter struct {
	// typeName names the Go type accepted by the writer.
	typeName string

	// appendFunc names the element append function.
	appendFunc string
}

// compositeWriter builds the typed table entry for a collection with a known Go layout.
// Custom destinations, dynamic fields and float transports keep their existing codec.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helpers.
// Takes parameter (*sqlmodel.QueryParameter) which describes the SQL parameter.
// Takes mappings (gomodel.GoTypeResolver) which resolves SQL types to Go types.
// Takes structs (map[string][]gomodel.GoField) which maps generated struct names to their
// fields.
//
// Returns string which names the typed writer, or is empty when none applies.
func compositeWriter(vocabulary helpers.Vocabulary, parameter *sqlmodel.QueryParameter, mappings gomodel.GoTypeResolver, structs map[string][]gomodel.GoField) string {
	if mappings == nil || parameter.Nullable || parameter.IsOptional || parameter.IsSlice || gomodel.ParameterOverride(mappings, parameter) != nil {
		return ""
	}
	sqlType := &parameter.SQLType
	switch sqlType.Category {
	case sqlmodel.TypeCategoryArray, sqlmodel.TypeCategoryMap, sqlmodel.TypeCategoryStruct:
	default:
		return ""
	}
	target := goast.ResolveGoType(*sqlType, false, mappings)
	writer := writeElement(vocabulary, target, sqlType, structs, 0)
	if writer.typeName == "" {
		return ""
	}
	result := vocabulary.Helper("ClickHouseVerbatim")
	return "func(value any) " + result + " { return " + result + "(" + writer.appendFunc + "(nil,value.(" + writer.typeName + "))) }"
}

// writeElement describes a scalar, a collection or one dereferenced optional element.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helpers.
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes sqlType (*sqlmodel.SQLType) which describes the SQL type.
// Takes structs (map[string][]gomodel.GoField) which maps generated struct names to their
// fields.
// Takes depth (int) which counts the current nesting level.
//
// Returns elementWriter which describes the Go type and its append function.
func writeElement(vocabulary helpers.Vocabulary, target gomodel.GoType, sqlType *sqlmodel.SQLType, structs map[string][]gomodel.GoField, depth int) elementWriter {
	if sqlType == nil || target.Package != "" || depth >= source.FormatDepth {
		return elementWriter{}
	}
	if name, pointer := strings.CutPrefix(target.Name, "*"); pointer {
		target.Name = name
		part := writeElement(vocabulary, target, sqlType, structs, depth+1)
		if part.typeName != "" {
			return collectionWriter("*"+part.typeName, vocabulary.Helper("ClickHouseAppendPointer"), part.appendFunc)
		}
		return elementWriter{}
	}
	switch sqlType.Category {
	case sqlmodel.TypeCategoryArray:
		name, list := strings.CutPrefix(target.Name, "[]")
		if !list {
			return elementWriter{}
		}
		target.Name = name
		part := writeElement(vocabulary, target, sqlType.ElementType, structs, depth+1)
		if part.typeName != "" {
			return collectionWriter("[]"+part.typeName, vocabulary.Helper("ClickHouseAppendList"), part.appendFunc)
		}
	case sqlmodel.TypeCategoryMap:
		return mapWriter(vocabulary, target, sqlType, structs, depth)
	case sqlmodel.TypeCategoryStruct:
		return tupleWriter(vocabulary, target, sqlType, structs, depth)
	default:
		return scalarWriter(vocabulary, target, sqlType)
	}
	return elementWriter{}
}

// scalarWriter names the scalar appender of the planned Go type.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helpers.
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes sqlType (*sqlmodel.SQLType) which describes the SQL type.
//
// Returns elementWriter which describes the Go type and its append function.
func scalarWriter(vocabulary helpers.Vocabulary, target gomodel.GoType, sqlType *sqlmodel.SQLType) elementWriter {
	_, fn := primitiveWriters(sqlType.Category, gogen.BuiltinKind(target))
	if fn != "" {
		name := vocabulary.Helper(fn)
		if sqlType.Category == sqlmodel.TypeCategoryInteger {
			name += "[" + target.Name + "]"
		}
		return elementWriter{typeName: target.Name, appendFunc: name}
	}
	return elementWriter{}
}

// mapWriter combines the known driver representations of the keys and values.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helpers.
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes sqlType (*sqlmodel.SQLType) which describes the SQL type.
// Takes structs (map[string][]gomodel.GoField) which maps generated struct names to their
// fields.
// Takes depth (int) which counts the current nesting level.
//
// Returns elementWriter which describes the Go type and its append function.
func mapWriter(vocabulary helpers.Vocabulary, target gomodel.GoType, sqlType *sqlmodel.SQLType, structs map[string][]gomodel.GoField, depth int) elementWriter {
	if target.Name != "" || target.Composite == nil || target.Composite.Kind != gomodel.GoCompositeMap || target.Composite.Key == nil || target.Composite.Value == nil {
		return elementWriter{}
	}
	key := writeElement(vocabulary, *target.Composite.Key, sqlType.KeyType, structs, depth+1)
	value := writeElement(vocabulary, *target.Composite.Value, sqlType.ElementType, structs, depth+1)
	if key.typeName != "" && value.typeName != "" {
		return collectionWriter("map["+key.typeName+"]"+value.typeName, vocabulary.Helper("ClickHouseAppendPairs"), key.appendFunc, value.appendFunc)
	}
	return elementWriter{}
}

// collectionWriter adapts the child element writers to the concrete collection type.
//
// Takes typeName (string) which names the collection's Go type.
// Takes helper (string) which names the collection writer.
// Takes children (...string) which supplies the element writer expressions.
//
// Returns elementWriter which describes the Go type and its append function.
func collectionWriter(typeName, helper string, children ...string) elementWriter {
	return elementWriter{typeName: typeName, appendFunc: "func(out []byte, value " + typeName + ") []byte { return " + helper + "(out,value," + strings.Join(children, ",") + ") }"}
}

// tupleWriter selects each field by its collision-resolved Go name and preserves SQL
// ordinal order. An opaque tuple cannot supply the same representation at compile time.
//
// Takes vocabulary (helpers.Vocabulary) which names the generated helpers.
// Takes target (gomodel.GoType) which describes the Go type to convert.
// Takes sqlType (*sqlmodel.SQLType) which describes the SQL type.
// Takes structs (map[string][]gomodel.GoField) which maps generated struct names to their
// fields.
// Takes depth (int) which counts the current nesting level.
//
// Returns elementWriter which describes the Go type and its append function.
func tupleWriter(vocabulary helpers.Vocabulary, target gomodel.GoType, sqlType *sqlmodel.SQLType, structs map[string][]gomodel.GoField, depth int) elementWriter {
	fields := structs[target.Name]
	if !token.IsIdentifier(target.Name) || len(fields) == 0 || len(fields) != len(sqlType.StructFields) {
		return elementWriter{}
	}
	var body strings.Builder
	body.WriteString("func(out []byte, value " + target.Name + ") []byte { out=append(out,'(');")
	for i, field := range fields {
		part := writeElement(vocabulary, field.Type, &sqlType.StructFields[i].SQLType, structs, depth+1)
		if part.typeName == "" || !token.IsIdentifier(field.Name) {
			return elementWriter{}
		}
		if i > 0 {
			body.WriteString("out=append(out,',',' ');")
		}
		body.WriteString("out=" + part.appendFunc + "(out,value." + field.Name + ");")
	}
	body.WriteString("return append(out,')') }")
	return elementWriter{typeName: target.Name, appendFunc: body.String()}
}
