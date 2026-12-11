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

package methods

import (
	"errors"
	"fmt"

	"seagull.sh/seagull/internal/gogen"
)

var (
	// errUnwrappableColumn reports a column the driver can only read as JSON that the
	// query's SQL cannot wrap.
	errUnwrappableColumn = errors.New("column cannot be auto-decoded in this query shape")
)

// CheckColumnsReadable rejects scanned columns that need JSON conversion when the query
// template cannot wrap them.
//
// Commands that do not scan result rows skip the check.
//
// Takes emission (*gogen.PackagePlan) which supplies the dialect's JSON function.
// Takes query (*gogen.Query) which holds the output columns and their read plans.
//
// Returns error which names the first unreadable column, or nil when none are found.
func CheckColumnsReadable(emission *gogen.PackagePlan, query *gogen.Query) error {
	if !HasOutputColumns(query.Analysed) {
		return nil
	}
	columns := query.Analysed.OutputColumns
	for index := range columns {
		if !query.Reads[index].Unwrapped {
			continue
		}
		return fmt.Errorf(
			"query %q: column %q %w (a compound UNION/INTERSECT/EXCEPT query, or a SELECT or RETURNING "+
				"projection item the generator cannot rewrite, such as an unaliased expression or a star "+
				"mixed with other items); rewrite it as an explicit aliased projection so the generator can "+
				"wrap it in %s() for typed scanning",
			query.Analysed.Name, columns[index].Name, errUnwrappableColumn, emission.Dialect().ToJSON)
	}
	return nil
}
