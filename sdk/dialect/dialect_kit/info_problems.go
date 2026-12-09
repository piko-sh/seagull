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

// InfoProblems checks the metadata required for analysis and SQL generation.
//
// Takes info (*Info) which is the dialect's description.
//
// Returns []string which names each missing or unusable field in a fixed order, or nil
// when the Info is complete.
func InfoProblems(info *Info) []string {
	return dialectport.InfoProblems(info)
}
