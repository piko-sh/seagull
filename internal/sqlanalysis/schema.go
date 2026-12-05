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

package sqlanalysis

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"seagull.sh/seagull/internal/diag"
)

// schemaType is the JSON Schema keyword specifying the JSON value type.
const schemaType = "type"

// JSONSchema encodes the version 1 analysis schema and panics if JSON encoding fails.
//
// Returns []byte which is the indented schema with a trailing newline.
func JSONSchema() []byte {
	defs := make(map[string]any)
	root := schemaFor(reflect.TypeFor[document](), defs)
	root["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	root["$id"] = "https://seagull.sh/analysis.schema.json"
	root["title"] = "Seagull SQL analysis"
	root["description"] = "Experimental. A versioned analysis of the selected project databases."
	root["$defs"] = defs
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(encoded, '\n')
}

// schemaFor describes the representation used by documentValue, reusing definitions for
// named structs, including the recursive SQL type.
//
// Takes t (reflect.Type) which is reachable from the document.
// Takes defs (map[string]any) which collects the document's named definitions.
//
// Returns map[string]any which is the JSON Schema for that type.
func schemaFor(t reflect.Type, defs map[string]any) map[string]any {
	if t == reflect.TypeFor[diag.SourceOrigin]() {
		return map[string]any{schemaType: "string", "enum": []string{diag.OriginMigration.String(), diag.OriginQuery.String(), diag.OriginSchema.String()}}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return map[string]any{"anyOf": []any{schemaFor(t.Elem(), defs), map[string]any{schemaType: "null"}}}
	case reflect.Struct:
		return objectSchema(t, defs)
	case reflect.Slice:
		return map[string]any{schemaType: "array", "items": schemaFor(t.Elem(), defs)}
	case reflect.Map:
		return map[string]any{schemaType: "object", "additionalProperties": schemaFor(t.Elem(), defs)}
	case reflect.Bool:
		return map[string]any{schemaType: "boolean"}
	case reflect.String:
		return map[string]any{schemaType: "string"}
	default:
		if t.Kind() == reflect.Uint8 && t.Implements(reflect.TypeFor[fmt.Stringer]()) {
			return map[string]any{schemaType: "string"}
		}
		return map[string]any{schemaType: "integer"}
	}
}

// objectSchema describes the fields the document writes for a struct. Registering a
// definition before inspecting its fields permits recursive SQL types.
//
// Takes t (reflect.Type) which is the struct type.
// Takes defs (map[string]any) which collects reusable definitions.
//
// Returns map[string]any which describes the object or refers to a named definition.
func objectSchema(t reflect.Type, defs map[string]any) map[string]any {
	name := t.Name()
	if t == reflect.TypeFor[document]() {
		name = "Document"
	}
	if name == "" {
		return map[string]any{schemaType: "object", "additionalProperties": false}
	}
	if _, exists := defs[name]; !exists {
		defs[name] = nil
		properties := make(map[string]any)
		required := make([]string, 0, t.NumField())
		for field := range t.Fields() {
			key, include := documentField(t, field)
			if !include {
				continue
			}
			properties[key] = schemaFor(field.Type, defs)
			if t == reflect.TypeFor[document]() && key == "version" {
				properties[key] = map[string]any{"const": Version, schemaType: "integer"}
			}
			if field.Tag.Get("analysis") != "optional" {
				required = append(required, key)
			}
		}
		slices.Sort(required)
		defs[name] = map[string]any{schemaType: "object", "required": required, "properties": properties, "additionalProperties": false}
	}
	return map[string]any{"$ref": "#/$defs/" + name}
}
