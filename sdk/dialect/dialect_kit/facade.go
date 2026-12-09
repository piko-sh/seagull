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
	"seagull.sh/seagull/sdk/dialect"
)

// Wrap adapts a DialectPort for the generator and analyser.
//
// The handle uses the original port. The generator validates the port's Info. A panic in
// Info or NormaliseTypeName is logged, and the handle returns its zero-handle result.
// Analysis, replay and pipeline boundaries may report a dialect panic as diagnostic Q070
// or an error matching seagull.ErrPanic.
//
// Takes port (DialectPort) which supplies the SQL rules, or is nil for an empty handle.
//
// Returns dialect.Dialect which holds port.
func Wrap(port DialectPort) dialect.Dialect {
	return dialectport.Wrap(port)
}
