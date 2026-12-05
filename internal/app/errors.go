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

package app

import (
	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/fault"
)

// DiagnosticsError reports a run with error-severity findings.
type DiagnosticsError = fault.DiagnosticsError

// diagnosticsErr reports a run with error-severity findings.
//
// Takes diagnostics ([]diag.SourceError) which holds the run's findings.
//
// Returns error which is the diagnostic failure, or nil.
func diagnosticsErr(diagnostics []diag.SourceError) error { return fault.DiagnosticsErr(diagnostics) }
