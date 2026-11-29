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

package dialect

import "errors"

// ErrForeignStatement is returned when a dialect is handed a statement another dialect
// parsed, which it cannot read.
var ErrForeignStatement = errors.New("the statement was parsed by another dialect")

// ErrArgumentsRefused is wrapped by a FunctionResolverPort's error when the engine
// refuses a call for the types of its arguments, such as DuckDB's sum over an INTERVAL.
// The analyser reports it as an error on the call, with the error's own text, rather than
// typing the call.
var ErrArgumentsRefused = errors.New("the engine refuses the call for its argument types")
