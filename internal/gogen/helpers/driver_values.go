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

package helpers

import "seagull.sh/seagull/internal/gomodel"

// DriverValues selects the parameter wrappers emitted in driver_values.go.
type DriverValues struct {
	// Float32 binds a signalling NaN through the driver's exact-width scalar constructor.
	Float32 *Float32Binding

	// NativeBinary sends binary fallback values directly to the driver's codec.
	NativeBinary bool

	// Unsigned includes exact wide unsigned parameter conversion.
	Unsigned bool

	// Values includes the wrapper binding a parameter through its driver.Valuer.
	Values bool

	// Text includes the wrapper binding bytes as text.
	Text bool

	// Documents includes the wrapper binding a JSON parameter as the document it encodes to.
	Documents bool

	// Binary includes the wrapper binding a binary parameter as the bytes it marshals itself
	// to.
	Binary bool

	// Decimals includes the wrapper binding a decimal held by a pointer that database/sql
	// would hand the driver as it is.
	Decimals bool
}

// Float32Binding describes the driver's explicitly typed binary32 parameter.
type Float32Binding struct {
	// Scalar names the generated helper for one value.
	Scalar string

	// Nullable names the generated helper for a generated nullable value.
	Nullable string

	// Bind names the generated helper shared by Scalar and Nullable.
	Bind string

	// Constructor creates a typed scalar from a float32 and its SQL type.
	Constructor Code

	// SQLType selects the driver's four-byte floating-point type.
	SQLType Code
}

// File renders the selected wrappers from the shared parameter conversion source.
//
// Takes vocabulary (Vocabulary) which supplies generated names.
// Takes packageName (string) which names the generated package.
//
// Returns gomodel.GeneratedFile which owns the rendered source.
// Returns error when the helper source cannot be rendered.
func (wrappers DriverValues) File(vocabulary Vocabulary, packageName string) (gomodel.GeneratedFile, error) {
	const filename = "driver_values.go"
	data := &Data{
		Flags: map[string]bool{
			"value": wrappers.Values, "text": wrappers.Text, "json": wrappers.Documents,
			"binary": wrappers.Binary, "binaryArguments": wrappers.Binary && !wrappers.NativeBinary,
			"decimal": wrappers.Decimals, "unsigned": wrappers.Unsigned, "float32": wrappers.Float32 != nil,
		},
		Values:  map[string]any{"nativeBinary": wrappers.NativeBinary},
		Renames: nil,
		Package: packageName,
	}
	if binding := wrappers.Float32; binding != nil {
		data.Values["float32Constructor"] = binding.Constructor
		data.Values["float32Type"] = binding.SQLType
		data.Renames = map[string]string{
			"sglDriverFloat32":     vocabulary.Helper(binding.Scalar),
			"sglDriverNullFloat32": vocabulary.Helper(binding.Nullable),
			"sglDriverBindFloat32": vocabulary.Helper(binding.Bind),
		}
	}
	return SharedSources.File(filename, filename, vocabulary, data)
}
