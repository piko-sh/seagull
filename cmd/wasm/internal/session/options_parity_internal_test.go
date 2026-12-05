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
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"seagull.sh/seagull"
	"seagull.sh/seagull/cmd/internal/config"
)

func boolFieldNames(structType reflect.Type, nested bool) map[string]bool {
	names := map[string]bool{}
	for field := range structType.Fields() {
		switch {
		case field.Type.Kind() == reflect.Bool || field.Type == reflect.TypeFor[*bool]():
			names[field.Name] = true
		case nested && field.Type.Kind() == reflect.Struct:
			for name := range boolFieldNames(field.Type, nested) {
				names[name] = true
			}
		}
	}
	return names
}

func TestEveryGeneratorSwitchReachesSglYamlAndThePlayground(t *testing.T) {
	t.Parallel()

	preset := boolFieldNames(reflect.TypeFor[seagull.Preset](), false)
	configured := boolFieldNames(reflect.TypeFor[config.Go](), true)
	for name := range preset {
		if !configured[name] {
			t.Errorf("seagull.Preset.%s has no sgl.yaml field in config.Go", name)
		}
	}
	switches := switchSettings(reflect.TypeFor[config.Go]())
	data, err := json.Marshal(map[string]any{"go": switches})
	if err != nil {
		t.Fatal(err)
	}
	var expected config.Go
	raw, err := json.Marshal(switches)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	resolved := project{database: &config.Database{}}
	if err := resolved.applySettings(data); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(expected, resolved.database.Go) {
		t.Fatalf("playground switches = %#v, want %#v", resolved.database.Go, expected)
	}

}

func switchSettings(section reflect.Type) map[string]any {
	values := map[string]any{}
	for field := range section.Fields() {
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		switch {
		case field.Type.Kind() == reflect.Bool, field.Type == reflect.TypeFor[*bool]():
			values[key] = true
		case field.Type.Kind() == reflect.Struct:
			values[key] = switchSettings(field.Type)
		}
	}
	return values
}
