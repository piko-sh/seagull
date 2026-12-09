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

var (
	// ErrUnsupportedServerVersion is returned for a server version that is not a version
	// such as 8.4 or 9.7.4, or one the dialect does not support.
	ErrUnsupportedServerVersion = dialectport.ErrUnsupportedServerVersion
)

type (
	// ServerVersion identifies the database release used for SQL analysis. The zero value
	// selects the dialect's default release.
	ServerVersion = dialectport.ServerVersion

	// ServerVersionRange is the releases of a database server a dialect supports, and the
	// release it assumes when none is set.
	ServerVersionRange = dialectport.ServerVersionRange
)

// ParseServerVersion reads a server version written as major[.minor[.patch]], such as 18,
// 8.4 or 9.7.4.
//
// Takes text (string) which is the version. Each part is a decimal number of at most nine
// digits, without a sign or surrounding space.
//
// Returns ServerVersion which is the version, missing parts zero.
// Returns error which wraps ErrUnsupportedServerVersion when the text is not a version.
func ParseServerVersion(text string) (ServerVersion, error) {
	return dialectport.ParseServerVersion(text)
}
