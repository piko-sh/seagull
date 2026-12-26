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
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"seagull.sh/seagull"
)

const (
	// directivesField is the path in seagull.Preset of the directive prefixes.
	directivesField = "Directives."

	// prefixesKey is the sgl.yaml key that lists the directive prefixes.
	prefixesKey = "directives.prefixes"
)

// Library converts a configured function to a library declaration.
//
// Returns seagull.CustomFunction which owns a copy of the argument list.
func (f *CustomFunction) Library() seagull.CustomFunction {
	return seagull.CustomFunction{
		Name:         f.Name,
		ReturnType:   f.ReturnType,
		Nullable:     seagull.CustomNullability(f.Nullable),
		DataAccess:   seagull.CustomDataAccess(f.DataAccess),
		Arguments:    slices.Clone(f.Arguments),
		MinArguments: f.MinArguments,
		IsAggregate:  f.IsAggregate,
		IsVariadic:   f.IsVariadic,
	}
}

// Preset applies project and database settings to the default preset, leaving type slots
// unchanged.
//
// Configured directive prefixes replace the defaults and are removed from the foreign
// prefix list.
//
// Takes database (*Database) which supplies the generation settings.
//
// Returns seagull.Preset which contains the configured defaults.
func (c *Config) Preset(database *Database) seagull.Preset {
	chosen := seagull.DefaultPreset()
	if prefixes := c.Directives.Prefixes; len(prefixes) > 0 {
		chosen.Directives.Canonical = prefixes[0]
		chosen.Directives.Aliases = slices.Clone(prefixes[1:])
		chosen.Directives.Foreign = slices.DeleteFunc(chosen.Directives.Foreign, func(foreign string) bool {
			return slices.Contains(prefixes, foreign)
		})
	}
	chosen.Directives.RequireCanonical = c.Directives.RequireCanonical
	chosen.NonNullElements = database.Go.Types.NonNullElements
	chosen.KeepStars = database.Go.KeepStars
	chosen.EmptySlices = database.Go.EmptySlices
	chosen.NullablePointers = database.Go.NullablePointers
	chosen.DocComments = database.Go.DocComments
	chosen.ReuseModels = database.Go.ReuseModels
	chosen.AlignFields = database.Go.AlignFields
	chosen.WrapErrors = database.Go.WrapErrors
	if database.Go.ModernIdioms != nil {
		chosen.ModernIdioms = *database.Go.ModernIdioms
	}
	chosen.StructTags = maps.Clone(database.Go.StructTags)
	chosen.Interface.Enabled = database.Go.Interface.Enabled
	if name := database.Go.Interface.Name; name != "" {
		chosen.Interface.Name = name
	}
	chosen.JSONTags = seagull.JSONTags{
		Case:      seagull.JSONCase(database.Go.JSONTags.Case),
		Omit:      database.Go.JSONTags.Omit,
		OmitEmpty: database.Go.JSONTags.OmitEmpty,
	}
	chosen.QueryNames = seagull.QueryNames{
		Enabled:  database.Go.QueryNames.Enabled,
		File:     database.Go.QueryNames.File,
		Function: database.Go.QueryNames.Function,
	}
	return chosen
}

// presetKey maps a preset field to its sgl.yaml path.
//
// Takes field (string) which names a Go field or indexed directive alias.
//
// Returns string which names the corresponding go key or directive prefix.
func presetKey(field string) string {
	directive, isDirective := strings.CutPrefix(field, directivesField)
	if !isDirective {
		return "go." + fieldKey(reflect.TypeFor[Go](), field)
	}
	list, index, indexed := splitIndex(directive)
	switch {
	case list == "Canonical":
		return prefixesKey + "[0]"
	case list == "Aliases" && indexed:
		return prefixesKey + "[" + strconv.Itoa(index+1) + "]"
	default:
		return prefixesKey
	}
}

// fieldKey translates a dotted Go field path to sgl.yaml keys, preserving indices and
// unknown names.
//
// Takes structType (reflect.Type) which identifies the configuration struct.
// Takes field (string) which names the Go field path.
//
// Returns string which names the configuration key path.
func fieldKey(structType reflect.Type, field string) string {
	parts := strings.Split(field, ".")
	keys := make([]string, 0, len(parts))
	current := structType
	for _, part := range parts {
		name, suffix := part, ""
		if bracket := strings.IndexByte(part, '['); bracket >= 0 {
			name, suffix = part[:bracket], part[bracket:]
		}
		found, ok := reflect.StructField{}, false
		if current != nil && current.Kind() == reflect.Struct {
			found, ok = current.FieldByName(name)
		}
		if !ok {
			keys = append(keys, part)
			current = nil
			continue
		}
		key, _, _ := strings.Cut(found.Tag.Get("yaml"), ",")
		keys = append(keys, key+suffix)
		current = found.Type
	}
	return strings.Join(keys, ".")
}

// splitIndex splits an indexed field name such as Aliases[2] into its name and index.
//
// Takes field (string) which is the field name.
//
// Returns string which is the name without the index.
// Returns int which is the index, or zero.
// Returns bool which is false when the name carries no readable index.
func splitIndex(field string) (string, int, bool) {
	name, rest, found := strings.Cut(field, "[")
	if !found {
		return field, 0, false
	}
	index, err := strconv.Atoi(strings.TrimSuffix(rest, "]"))
	return name, index, err == nil
}
