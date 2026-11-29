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

package sqlmodel

import (
	"fmt"
	"strings"
)

// functionSetting pairs a configuration spelling with a catalogue setting.
type functionSetting[T ~uint8] struct {
	// value is the catalogue setting for the spelling.
	value T

	// name is the accepted configuration spelling.
	name string
}

// nullabilitySettings lists SQL function nullability settings with the default first.
var nullabilitySettings = []functionSetting[FunctionNullableBehaviour]{
	{name: "null_on_null", value: FunctionNullableReturnsNullOnNull},
	{name: "never_null", value: FunctionNullableNeverNull},
	{name: "called_on_null", value: FunctionNullableCalledOnNull},
}

// dataAccessSettings lists SQL function data access settings with the default first.
var dataAccessSettings = []functionSetting[FunctionDataAccess]{
	{name: "read_only", value: DataAccessReadOnly},
	{name: "modifies_data", value: DataAccessModifiesData},
}

// settingNames returns the explicit configuration spellings in reference order.
//
// Takes settings ([]functionSetting[T]) which lists the settings in reference order.
//
// Returns []string which lists the spellings in the supplied order.
func settingNames[T ~uint8](settings []functionSetting[T]) []string {
	names := make([]string, len(settings))
	for i, setting := range settings {
		names[i] = setting.name
	}
	return names
}

// readFunctionSetting resolves a configuration value, including its empty default.
//
// Takes text (string) which gives the configuration spelling, or is empty for the
// default.
// Takes settings ([]functionSetting[T]) which lists accepted settings with the default
// first.
//
// Returns T which holds the selected setting, or the default for empty or unknown text.
// Returns error which reports an unknown spelling.
func readFunctionSetting[T ~uint8](text string, settings []functionSetting[T]) (T, error) {
	if text == "" {
		return settings[0].value, nil
	}
	for _, setting := range settings {
		if setting.name == text {
			return setting.value, nil
		}
	}
	names := settingNames(settings)
	return settings[0].value, fmt.Errorf("%q must be %s or %s", text, strings.Join(names[:len(names)-1], ", "), names[len(names)-1])
}

// CustomNullability configures how a declared SQL function handles NULL.
type CustomNullability string

// Values lists the accepted non-empty configuration spellings in reference order.
//
// Returns []string which the caller can modify.
func (CustomNullability) Values() []string { return settingNames(nullabilitySettings) }

// UnmarshalText accepts a published setting or the empty default.
//
// Takes text ([]byte) which holds the configuration spelling.
//
// Returns error when the setting is unknown.
func (setting *CustomNullability) UnmarshalText(text []byte) error {
	candidate := CustomNullability(text)
	if _, err := ResolveCustomNullability(candidate); err != nil {
		return err
	}
	*setting = candidate
	return nil
}

// ResolveCustomNullability returns the catalogue fact for a function setting.
//
// Takes setting (CustomNullability) which supplies the configured spelling.
//
// Returns FunctionNullableBehaviour which defaults for an empty or unknown setting.
// Returns error when the setting is unknown.
func ResolveCustomNullability(setting CustomNullability) (FunctionNullableBehaviour, error) {
	return readFunctionSetting(string(setting), nullabilitySettings)
}

// CustomDataAccess configures whether a declared SQL function can change data.
type CustomDataAccess string

// Values lists the accepted non-empty configuration spellings in reference order.
//
// Returns []string which the caller can modify.
func (CustomDataAccess) Values() []string { return settingNames(dataAccessSettings) }

// UnmarshalText accepts a published setting or the empty default.
//
// Takes text ([]byte) which holds the configuration spelling.
//
// Returns error when the setting is unknown.
func (setting *CustomDataAccess) UnmarshalText(text []byte) error {
	candidate := CustomDataAccess(text)
	if _, err := ResolveCustomDataAccess(candidate); err != nil {
		return err
	}
	*setting = candidate
	return nil
}

// ResolveCustomDataAccess returns the catalogue fact for a function setting.
//
// Takes setting (CustomDataAccess) which supplies the configured spelling.
//
// Returns FunctionDataAccess which defaults for an empty or unknown setting.
// Returns error when the setting is unknown.
func ResolveCustomDataAccess(setting CustomDataAccess) (FunctionDataAccess, error) {
	return readFunctionSetting(string(setting), dataAccessSettings)
}
