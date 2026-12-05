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

package session

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"
)

// applySettings updates the selected database from a settings object.
//
// A dialect change takes effect before its options are checked.
//
// Takes raw (json.RawMessage) which contains the settings JSON.
//
// Returns error when the settings exceed a limit or cannot be decoded or applied.
func (p *project) applySettings(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	if err := checkSettingsSize(raw); err != nil {
		return err
	}
	var sections struct {
		Dialect        *string         `json:"dialect"`
		Go             json.RawMessage `json:"go"`
		DialectOptions json.RawMessage `json:"dialect_options"`
	}
	if err := decodeSetting("settings", raw, &sections); err != nil {
		return err
	}
	if sections.Dialect != nil {
		p.database.Dialect = *sections.Dialect
	}
	if err := patchSection("settings.go", sections.Go, reflect.ValueOf(&p.database.Go).Elem(), nil); err != nil {
		return err
	}
	return patchSection("settings.dialect_options", sections.DialectOptions, reflect.ValueOf(&p.database.DialectOptions).Elem(), p.takes)
}

// patchSection updates the supplied fields of a configuration section.
//
// Nested objects keep omitted fields. Maps and slices replace the whole collection.
//
// Takes path (string) which names the setting in error messages.
// Takes raw (json.RawMessage) which contains a JSON object, or is empty to leave the
// section unchanged.
// Takes section (reflect.Value) which holds the writable configuration struct.
// Takes takes (func(string) bool) which selects applicable keys, or is nil to accept
// every key.
//
// Returns error when a key is unknown or an update fails.
func patchSection(path string, raw json.RawMessage, section reflect.Value, takes func(string) bool) error {
	if len(raw) == 0 {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if fields == nil {
		return fmt.Errorf("%s must be an object", path)
	}
	for field, dest := range section.Fields() {
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		data, ok := fields[key]
		if !ok {
			continue
		}
		delete(fields, key)
		child := path + "." + key
		if err := patchSetting(child, data, dest, key, takes); err != nil {
			return err
		}
	}

	if len(fields) > 0 {
		return fmt.Errorf("unknown setting %s.%s", path, slices.Sorted(maps.Keys(fields))[0])
	}
	return nil
}

// patchSetting merges a nested struct or replaces an applicable field.
//
// Takes path (string) which names the setting in error messages.
// Takes data (json.RawMessage) which contains the replacement JSON.
// Takes dest (reflect.Value) which holds the destination field.
// Takes key (string) which names the field.
// Takes takes (func(string) bool) which selects applicable keys, or is nil to accept
// every key.
//
// Returns error when a field cannot be decoded or a nested section is invalid.
func patchSetting(path string, data json.RawMessage, dest reflect.Value, key string, takes func(string) bool) error {
	if dest.Kind() == reflect.Struct {
		return patchSection(path, data, dest, nil)
	}
	replacement := reflect.New(dest.Type())
	if err := decodeSetting(path, data, replacement.Interface()); err != nil {
		return err
	}
	if takes == nil || takes(key) {
		dest.Set(replacement.Elem())
	}
	return nil
}

// decodeSetting decodes a setting and rejects unknown object fields.
//
// Takes path (string) which names the setting in error messages.
// Takes data (json.RawMessage) which contains the JSON setting.
// Takes dest (any) which points to the destination.
//
// Returns error when decoding fails.
func decodeSetting(path string, data json.RawMessage, dest any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// checkSettingsSize checks size and nesting limits throughout a settings document.
//
// Takes raw (json.RawMessage) which contains the JSON settings.
//
// Returns error when decoding fails or a value is null, too large or too deeply nested.
func checkSettingsSize(raw json.RawMessage) error {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	return checkSettingValue("settings", value, 0)
}

// checkSettingValue checks a setting and its children against the playground limits.
//
// Takes path (string) which names the setting in error messages.
// Takes value (any) which holds the decoded setting.
// Takes depth (int) which counts nesting levels below the root.
//
// Returns error when the setting or a child is null, oversized or too deeply nested.
func checkSettingValue(path string, value any, depth int) error {
	const maxDepth = 16
	if depth > maxDepth {
		return fmt.Errorf("%s exceeds %d levels of settings", path, maxDepth)
	}
	switch item := value.(type) {
	case nil:
		return fmt.Errorf("%s must have a value", path)
	case string:
		return checkSettingText(path, item)
	case []any:
		if err := checkSettingCount(path, len(item)); err != nil {
			return err
		}
		for _, v := range item {
			if err := checkSettingValue(path, v, depth+1); err != nil {
				return err
			}
		}
	case map[string]any:
		return checkSettingObject(path, item, depth)
	}
	return nil
}

// checkSettingObject checks the object size, then its keys and values in key order.
//
// Takes path (string) which names the setting in error messages.
// Takes object (map[string]any) which maps setting names to decoded values.
// Takes depth (int) which counts nesting levels below the root.
//
// Returns error at the first invalid key or value, or when the object is too large.
func checkSettingObject(path string, object map[string]any, depth int) error {
	if err := checkSettingCount(path, len(object)); err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(object)) {
		if err := checkSettingText(path, key); err != nil {
			return err
		}
		if err := checkSettingValue(path+"."+key, object[key], depth+1); err != nil {
			return err
		}
	}
	return nil
}

// checkSettingCount limits the number of entries in a collection.
//
// Takes path (string) which names the setting in error messages.
// Takes count (int) which counts the entries.
//
// Returns error which wraps errOverLimit when the count exceeds maxSettingsEntries.
func checkSettingCount(path string, count int) error {
	if count > maxSettingsEntries {
		return fmt.Errorf("%s holds %d entries, %w: at most %d", path, count, errOverLimit, maxSettingsEntries)
	}
	return nil
}

// checkSettingText limits a setting string in Unicode code points.
//
// Takes path (string) which names the setting in error messages.
// Takes value (string) which contains the text to measure.
//
// Returns error which wraps errOverLimit when the text exceeds maxSettingsTextRunes.
func checkSettingText(path, value string) error {
	if count := utf8.RuneCountInString(value); count > maxSettingsTextRunes {
		return fmt.Errorf("%s holds a text of %d characters, %w: at most %d", path, count, errOverLimit, maxSettingsTextRunes)
	}
	return nil
}
