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

import "seagull.sh/seagull/internal/diag"

// TypeDeclaration retains the text and location of a user-declared destination type.
type TypeDeclaration struct {
	// Target is the column or type name as declared.
	Target string

	// Text is the uninterpreted type spelling.
	Text string

	// Filename identifies the file containing the declaration.
	Filename string

	// Span locates the declaration's value, including its quotes.
	Span diag.TextSpan
}

// FieldDeclaration retains the original text and location of a field annotation. The SQL
// analyser preserves it for a consumer that understands the annotation.
type FieldDeclaration TypeDeclaration

// ColumnOverride describes configured declarations and nullability for one SQL column.
type ColumnOverride struct {
	// NonNullElements states the declared nullability of collection elements.
	NonNullElements *bool

	// Declaration holds the raw destination, when supplied.
	Declaration *TypeDeclaration

	// Column is the qualified column spelling.
	Column string
}
