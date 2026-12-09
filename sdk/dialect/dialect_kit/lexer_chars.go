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

package dialect_kit

import (
	"seagull.sh/seagull/internal/dialect/dialectkit"
)

// IsIdentStart checks whether a rune may begin an identifier.
//
// Takes character (rune) which is the rune to classify.
//
// Returns bool which is true for Unicode letters and underscore.
func IsIdentStart(character rune) bool {
	return dialectkit.IsIdentStart(character)
}

// IsIdentPart checks whether a rune may follow the first character of an identifier.
//
// Takes character (rune) which is the rune to classify.
//
// Returns bool which is true for Unicode letters, underscore or Unicode decimal digits.
func IsIdentPart(character rune) bool {
	return dialectkit.IsIdentPart(character)
}

// IsDigit reports whether the byte is an ASCII decimal digit.
//
// Takes character (byte) which is the byte to classify.
//
// Returns bool which is true for bytes in the range '0' to '9'.
func IsDigit(character byte) bool {
	return dialectkit.IsDigit(character)
}
