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

package config

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/drivername"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_registry"
	"seagull.sh/seagull/sdk/migrate"
)

const (
	// schemaDialect is the JSON Schema draft the generated schema declares.
	schemaDialect = "https://json-schema.org/draft/2020-12/schema"

	// schemaIdentifier is the canonical URL of the schema.
	schemaIdentifier = "https://seagull.sh/sgl.schema.json"

	// schemaKeyType is the JSON Schema keyword naming a value's type.
	schemaKeyType = "type"
)

var (
	// enumerations lists accepted values by key, excluding the empty default.
	enumerations = map[string][]string{
		"lock":        migrate.LockModeNames(),
		"nullable":    seagull.CustomFunctionNullabilities(),
		"data_access": seagull.CustomFunctionDataAccesses(),
		"case":        jsonCaseNames(),
	}

	// examples lists the stock values of keys a custom sgl binary can extend, such as a
	// dialect or emitter registered through the cli package.
	examples = map[string][]string{
		"driver":  {drivername.DatabaseSQL, drivername.PGX, drivername.ClickHouse},
		"dialect": dialect_registry.Names(),
	}

	// patterns lists the regular expression the values of particular string keys match.
	patterns = map[string]string{
		"server_version": dialect.ServerVersionPattern(),
		"driver":         drivername.Pattern,
	}

	// maximums lists the largest value of particular integer keys. The values are the
	// ceilings the dialects accept for their parser limits.
	maximums = map[string]int{
		"max_parse_depth":          dialect_registry.MaxParseDepthCeiling,
		"max_tokens_per_statement": dialect_registry.MaxTokensPerStatementCeiling,
		"max_type_parse_depth":     dialect.MaxTypeDepth,
	}
)

// JSONSchema returns the JSON Schema describing sgl.yaml.
//
// Returns []byte which is the indented schema document, ending in a newline.
func JSONSchema() []byte {
	schema := schemaFor(reflect.TypeFor[Config]())
	schema["$schema"] = schemaDialect
	schema["$id"] = schemaIdentifier
	schema["title"] = "sgl.yaml"
	encoded, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return nil
	}
	return append(encoded, '\n')
}

// schemaFor builds the schema for one Go type.
//
// Takes reflectType (reflect.Type) which is described.
//
// Returns map[string]any which is the schema object.
func schemaFor(reflectType reflect.Type) map[string]any {
	switch reflectType.Kind() {
	case reflect.Pointer:
		return schemaFor(reflectType.Elem())
	case reflect.Struct:
		properties := make(map[string]any, reflectType.NumField())
		for field := range reflectType.Fields() {
			name := fieldName(field)
			properties[name] = annotated(name, schemaFor(field.Type))
		}
		object := map[string]any{schemaKeyType: "object", "properties": properties, "additionalProperties": false}
		if reflectType == reflect.TypeFor[Database]() {
			nonempty := map[string]any{"minLength": 1}
			object["not"] = map[string]any{
				"required":   []string{"schema_from", "schema_path"},
				"properties": map[string]any{"schema_from": nonempty, "schema_path": nonempty},
			}
		}
		return object
	case reflect.Slice:
		return map[string]any{schemaKeyType: "array", "items": schemaFor(reflectType.Elem())}
	case reflect.Map:
		return map[string]any{schemaKeyType: "object", "additionalProperties": schemaFor(reflectType.Elem())}
	case reflect.Bool:
		return map[string]any{schemaKeyType: "boolean"}
	case reflect.Int, reflect.Int64:
		return map[string]any{schemaKeyType: "integer"}
	default:
		return map[string]any{schemaKeyType: "string"}
	}
}

// annotated adds what the schema knows about a key's values to its property. That can be
// the values it accepts, examples of them, the pattern they match, or their range.
//
// Takes name (string) which is the key.
// Takes property (map[string]any) which is the key's schema, and is changed in place.
//
// Returns map[string]any which is property.
func annotated(name string, property map[string]any) map[string]any {
	if values, ok := enumerations[name]; ok {
		property["enum"] = values
	}
	if values, ok := examples[name]; ok {
		property["examples"] = values
	}
	if pattern, ok := patterns[name]; ok {
		property["pattern"] = pattern
	}
	if maximum, ok := maximums[name]; ok {
		property["minimum"] = 0
		property["maximum"] = maximum
	}
	return property
}

// fieldName returns the YAML key of a struct field.
//
// Takes field (reflect.StructField) which is inspected.
//
// Returns string which is the key.
func fieldName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
	return name
}

// knownKeys lists the keys the configuration accepts, for suggestions, either those of
// one struct type or every key.
//
// Takes typeName (string) which names a struct type of the configuration as a decoding
// error prints it, such as config.Go, or is empty for every key. A name that matches no
// type also gives every key.
//
// Returns []string which holds each key once, sorted.
func knownKeys(typeName string) []string {
	keys := make(map[string]bool)
	collectKeys(reflect.TypeFor[Config](), typeName, keys)
	if len(keys) == 0 && typeName != "" {
		return knownKeys("")
	}
	return slices.Sorted(maps.Keys(keys))
}

// collectKeys adds the YAML keys of reflectType and its nested structs to keys, or only
// those of the struct type named typeName when it is set.
//
// Takes reflectType (reflect.Type) which is walked.
// Takes typeName (string) which names the one struct type to collect, or is empty.
// Takes keys (map[string]bool) which receives the keys.
func collectKeys(reflectType reflect.Type, typeName string, keys map[string]bool) {
	switch reflectType.Kind() {
	case reflect.Pointer, reflect.Slice:
		collectKeys(reflectType.Elem(), typeName, keys)
	case reflect.Struct:
		collect := typeName == "" || reflectType.String() == typeName
		for field := range reflectType.Fields() {
			if collect {
				keys[fieldName(field)] = true
			}
			collectKeys(field.Type, typeName, keys)
		}
	default:
	}
}

// jsonCaseNames lists the library's json tag cases as text.
//
// Returns []string which holds one name per case.
func jsonCaseNames() []string {
	cases := seagull.JSONCases()
	names := make([]string, len(cases))
	for index, style := range cases {
		names[index] = string(style)
	}
	return names
}
