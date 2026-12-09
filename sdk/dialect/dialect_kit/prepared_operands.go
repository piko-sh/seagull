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
	dialectport "seagull.sh/seagull/internal/dialect"
)

const (
	// PreparedValue is an expression with its own type, which may be unknown.
	PreparedValue = dialectport.PreparedValue

	// PreparedMarker is an expression whose markers can take a type from their context.
	PreparedMarker = dialectport.PreparedMarker

	// PreparedNull is a literal SQL NULL.
	PreparedNull = dialectport.PreparedNull
)

type (
	// PreparedPeer describes the expression beside an operand that needs a parameter type.
	PreparedPeer = dialectport.PreparedPeer

	// PreparedInput records the domain an operator assigns to a marker operand.
	PreparedInput = dialectport.PreparedInput

	// PreparedOperandsPort describes how a dialect types the inputs of operators and casts.
	// The result type of an operator or cast is a separate fact.
	PreparedOperandsPort = dialectport.PreparedOperandsPort

	// OpenBinaryResultPort types a binary expression containing a literal NULL or
	// placeholders whose runtime types have yet to be selected.
	OpenBinaryResultPort = dialectport.OpenBinaryResultPort
)
