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
	"io"
	"reflect"
	"strings"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/sqlmodel"
)

// Version identifies the experimental analysis JSON document format.
const Version = 1

// Database identifies an analysis within a project.
type Database struct {
	// Analysis contains the SQL facts for this database.
	Analysis *Analysis

	// Name identifies the configured database.
	Name string

	// Dialect names the dialect used to analyse it.
	Dialect string
}

// document contains each selected database in configuration order.
type document struct {
	// Databases holds the SQL facts indexed by the database's declared name.
	Databases []Database

	// Version identifies the document format. Use Version when constructing a document.
	Version int
}

// WriteJSON writes one versioned SQL analysis document, preserving source SQL verbatim.
// Empty collections are emitted as arrays or objects.
//
// Takes writer (io.Writer) which receives the indented JSON and a final newline.
// Takes databases ([]Database) which contains each selected database in project order.
//
// Returns error when writing fails or a caller provides a cyclic SQL type.
func WriteJSON(writer io.Writer, databases []Database) error {
	value, err := documentValue(reflect.ValueOf(document{Databases: databases, Version: Version}), make(map[reflect.Value]bool))
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// documentValue represents a SQL fact using the same field names and scalar types as
// JSONSchema. Pointers can recur in the catalogue's array and composite types.
//
// Takes v (reflect.Value) which holds a reachable SQL fact.
// Takes active (map[reflect.Value]bool) which detects cycles along the current path.
//
// Returns any which can be encoded by encoding/json.
// Returns error when a supplied SQL type refers to itself.
func documentValue(v reflect.Value, active map[reflect.Value]bool) (any, error) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return nil, nil
		}
		pointer := reflect.ValueOf(v.Interface())
		if active[pointer] {
			return nil, fmt.Errorf("cyclic analysis value of type %s", v.Type())
		}
		active[pointer] = true
		defer delete(active, pointer)
		return documentValue(v.Elem(), active)
	case reflect.Struct:
		return objectValue(v, active)
	case reflect.Slice:
		return listValue(v, active)
	case reflect.Map:
		return mapValue(v, active)
	default:
		if origin, ok := reflect.TypeAssert[diag.SourceOrigin](v); ok {
			name, err := origin.MarshalText()
			return string(name), err
		}
		if name, ok := reflect.TypeAssert[fmt.Stringer](v); ok && v.Kind() == reflect.Uint8 {
			return name.String(), nil
		}
		return v.Interface(), nil
	}
}

// documentField selects exported SQL facts for the JSON document.
//
// Takes owner (reflect.Type) which declares the field.
// Takes field (reflect.StructField) which is inspected.
//
// Returns string which names the field in JSON.
// Returns bool which reports whether the field belongs to the document.
func documentField(owner reflect.Type, field reflect.StructField) (string, bool) {
	if !field.IsExported() || strings.SplitN(field.Tag.Get("json"), ",", 2)[0] == "-" {
		return "", false
	}
	if owner == reflect.TypeFor[sqlmodel.OutputColumn]() && field.Name == "EmbedName" {
		return "", false
	}
	return jsonName(field.Name), true
}

// jsonName converts Go field spelling to snake case, keeping initialisms together.
//
// Takes name (string) which names an exported field.
//
// Returns string which is its JSON key.
func jsonName(name string) string {
	var builder strings.Builder
	for i := range len(name) {
		c := name[i]
		if c >= 'A' && c <= 'Z' {
			if i > 0 && ((name[i-1] >= 'a' && name[i-1] <= 'z') || (i+1 < len(name) && name[i+1] >= 'a' && name[i+1] <= 'z')) {
				builder.WriteByte('_')
			}
			c += 'a' - 'A'
		}
		builder.WriteByte(c)
	}
	return builder.String()
}

// objectValue projects the exported SQL facts of an object.
//
// Takes v (reflect.Value) which holds the collection or struct.
// Takes active (map[reflect.Value]bool) which tracks visited pointers.
//
// Returns any which can be encoded by encoding/json.
// Returns error when the supplied product has a cycle.
func objectValue(v reflect.Value, active map[reflect.Value]bool) (any, error) {
	result := make(map[string]any, v.NumField())
	for field := range v.Type().Fields() {
		name, include := documentField(v.Type(), field)
		fieldValue := v.FieldByIndex(field.Index)
		if !include || (field.Tag.Get("analysis") == "optional" && fieldValue.IsZero()) {
			continue
		}
		value, err := documentValue(fieldValue, active)
		if err != nil {
			return nil, err
		}
		result[name] = value
	}
	return result, nil
}

// listValue preserves every item in SQL source order.
//
// Takes v (reflect.Value) which holds the collection or struct.
// Takes active (map[reflect.Value]bool) which tracks visited pointers.
//
// Returns any which can be encoded by encoding/json.
// Returns error when the supplied product has a cycle.
func listValue(v reflect.Value, active map[reflect.Value]bool) (any, error) {
	items := make([]any, v.Len())
	for i := range items {
		value, err := documentValue(v.Index(i), active)
		if err != nil {
			return nil, err
		}
		items[i] = value
	}
	return items, nil
}

// mapValue preserves each catalogue key as written.
//
// Takes v (reflect.Value) which holds the collection or struct.
// Takes active (map[reflect.Value]bool) which tracks visited pointers.
//
// Returns any which can be encoded by encoding/json.
// Returns error when the supplied product has a cycle.
func mapValue(v reflect.Value, active map[reflect.Value]bool) (any, error) {
	entries := make(map[string]any, v.Len())
	iter := v.MapRange()
	for iter.Next() {
		value, err := documentValue(iter.Value(), active)
		if err != nil {
			return nil, err
		}
		entries[iter.Key().String()] = value
	}
	return entries, nil
}
