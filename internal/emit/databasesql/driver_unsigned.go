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

package databasesql

import (
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// unsignedBindingWidth is the width of an unsigned integer whose high values fall
	// outside the signed range database/sql converts.
	unsignedBindingWidth = 64

	// suffixUnsignedArguments names the helper that keeps a runtime builder's wide unsigned
	// values exact.
	suffixUnsignedArguments = "UnsignedArguments"

	// suffixBinaryArguments names the helper that keeps a runtime builder's NULL byte
	// slices.
	suffixBinaryArguments = "BinaryArguments"
)

// bindsAsUnsigned reports whether a parameter is a wide unsigned integer the driver binds
// through exact decimal text.
//
// Takes profile (*driverProfile) which describes native driver binding.
// Takes parameter (*sqlmodel.QueryParameter) which holds the SQL type.
//
// Returns bool which is true for such a parameter, or for the elements of such a slice.
func bindsAsUnsigned(profile *driverProfile, parameter *sqlmodel.QueryParameter) bool {
	sqlType := &parameter.SQLType
	return profile.bindsUnsignedAsText && sqlType.Category == sqlmodel.TypeCategoryInteger && sqlType.Unsigned &&
		sqlType.Width == unsignedBindingWidth
}
