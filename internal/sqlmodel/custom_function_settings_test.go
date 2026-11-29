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

import "testing"

func TestDeclaredFunctionSettingsMatchTheirTextVocabulary(t *testing.T) {
	t.Parallel()
	for _, name := range (CustomNullability("")).Values() {
		var value CustomNullability
		if err := value.UnmarshalText([]byte(name)); err != nil || string(value) != name {
			t.Errorf("nullability %q: %q, %v", name, value, err)
		}
		if err := value.UnmarshalText([]byte("invalid")); err == nil || string(value) != name {
			t.Errorf("invalid nullability replaced %q", name)
		}
	}
	for _, name := range (CustomDataAccess("")).Values() {
		var value CustomDataAccess
		if err := value.UnmarshalText([]byte(name)); err != nil || string(value) != name {
			t.Errorf("data access %q: %q, %v", name, value, err)
		}
		if err := value.UnmarshalText([]byte("invalid")); err == nil || string(value) != name {
			t.Errorf("invalid data access replaced %q", name)
		}
	}
}
