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

package emitkit

import (
	"maps"
	"slices"
	"strings"

	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/structtag"
)

const (
	// optionSeparator separates a json tag's name and options.
	optionSeparator = ","

	// omitEmptyName names the json option that leaves out values encoding/json considers
	// empty.
	omitEmptyName = "omitempty"

	// omitZeroName names the json option that leaves out values whose IsZero method reports
	// zero. A NULL Null[T] is one, and omitempty never leaves it out since it is a struct.
	omitZeroName = "omitzero"

	// omitEmptyOption is the omitempty option as a json tag's value appends it.
	omitEmptyOption = optionSeparator + omitEmptyName

	// tagSeparator separates one tag of a field from the next.
	tagSeparator = " "
)

// FieldTags builds tags for generated column fields, with column tags taking precedence
// over style tags. The default is a json tag alone, and {name} expands to the safe,
// unique column name before case styling.
//
// Takes style (*emit.Style) which holds the json tag settings and the project-wide struct
// tags. FieldTags does not change it.
// Takes names ([]string) which are the names of the struct's columns, in field order.
// Takes columnTags ([]map[string]string) which holds, parallel to names, each column's
// own struct tags, nil for a column with none. It may be shorter than names, or nil.
//
// Returns []string which holds, parallel to names, each field's tag without its back
// quotes, or empty for a field that carries none.
func FieldTags(style *emit.Style, names []string, columnTags []map[string]string) []string {
	baseNames := goast.JSONTagNames(names)
	jsonNames := casedJSONNames(names, style.JSONTags.Case, baseNames)
	tags := make([]string, len(names))
	for index := range names {
		values := make(map[string]string, len(style.StructTags)+1)
		if !style.JSONTags.Omit {
			values[structtag.JSONKey] = jsonNames[index]
			if style.JSONTags.OmitEmpty {
				values[structtag.JSONKey] += omitEmptyOption
			}
		}
		maps.Copy(values, style.StructTags)
		if index < len(columnTags) {
			maps.Copy(values, columnTags[index])
		}
		tags[index] = renderTags(values, baseNames[index])
	}
	return tags
}

// TagForType adjusts a field's tag to its Go type. A field holding the generated Null
// type takes omitzero in place of omitempty, so a NULL value is left out as a nil pointer
// would be.
//
// Takes tag (string) which is the field's tag, without its back quotes.
// Takes goType (gomodel.GoType) which is the field's Go type.
//
// Returns string which is the adjusted tag.
func TagForType(tag string, goType gomodel.GoType) string {
	if !gomodel.IsNullValue(goType) {
		return tag
	}
	valueStart, valueEnd, found := jsonTagValue(tag)
	if !found {
		return tag
	}
	return tag[:valueStart] + omitZeroForOmitEmpty(tag[valueStart:valueEnd]) + tag[valueEnd:]
}

// jsonTagValue finds the quoted value of a tag's json key.
//
// Takes tag (string) which is the field's tag, without its back quotes.
//
// Returns start (int) which is the index of the value's first byte.
// Returns end (int) which is the index of the value's closing quote.
// Returns found (bool) which is false when the tag has no json key.
func jsonTagValue(tag string) (start, end int, found bool) {
	opening := structtag.JSONKey + `:"`
	for offset := 0; offset < len(tag); {
		index := strings.Index(tag[offset:], opening)
		if index < 0 {
			return 0, 0, false
		}
		keyStart := offset + index
		offset = keyStart + len(opening)
		if keyStart > 0 && tag[keyStart-1] != tagSeparator[0] {
			continue
		}
		length := strings.IndexByte(tag[offset:], '"')
		if length < 0 {
			return 0, 0, false
		}
		return offset, offset + length, true
	}
	return 0, 0, false
}

// omitZeroForOmitEmpty swaps a json tag value's omitempty option for omitzero.
//
// Takes value (string) which is the json tag's value, its name and then its options.
//
// Returns string which is the value with omitzero, or the value as it is when it has no
// omitempty option or already has omitzero.
func omitZeroForOmitEmpty(value string) string {
	parts := strings.Split(value, optionSeparator)
	options := parts[1:]
	if slices.Contains(options, omitZeroName) {
		return value
	}
	index := slices.Index(options, omitEmptyName)
	if index < 0 {
		return value
	}
	options[index] = omitZeroName
	return strings.Join(parts, optionSeparator)
}

// renderTags writes a field's tags, json first and then the others by key, each value's
// {name} replaced by the field's name.
//
// Takes values (map[string]string) which maps each key to its value.
// Takes name (string) which replaces {name}.
//
// Returns string which is the tag, or empty when there is none.
func renderTags(values map[string]string, name string) string {
	render := func(key string) string {
		return structtag.Render(key, strings.ReplaceAll(values[key], structtag.Placeholder, name))
	}
	if len(values) == 1 {
		for key := range values {
			return render(key)
		}
	}
	keys := slices.Sorted(maps.Keys(values))
	if position := slices.Index(keys, structtag.JSONKey); position > 0 {
		keys = slices.Concat([]string{structtag.JSONKey}, slices.Delete(keys, position, position+1))
	}
	rendered := make([]string, 0, len(keys))
	for _, key := range keys {
		rendered = append(rendered, render(key))
	}
	return strings.Join(rendered, tagSeparator)
}

// casedJSONNames returns the names json tags carry in a case style. For names as written
// they are the base names as they are, and otherwise each name's words in the style, made
// safe for a tag and unique in the struct.
//
// Takes names ([]string) which are the columns' names.
// Takes style (emit.JSONCase) which is the case style.
// Takes baseNames ([]string) which are the names made safe and unique, as written.
//
// Returns []string which holds the json names, parallel to names.
func casedJSONNames(names []string, style emit.JSONCase, baseNames []string) []string {
	if style == emit.JSONCaseAsWritten {
		return baseNames
	}
	cased := make([]string, len(names))
	for index, name := range names {
		cased[index] = style.TagName(name)
	}
	return goast.DisambiguateNames(cased)
}
