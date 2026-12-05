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

package kinds

import "fmt"

// Amount is a decimal that only implements sql.Scanner, as many decimal types do.
type Amount struct {
	// Text is the decimal's exact text.
	Text string
}

// Scan reads a decimal from its text.
//
// Takes source (any) which is the driver's value.
//
// Returns error when the value is not text.
func (amount *Amount) Scan(source any) error {
	switch value := source.(type) {
	case string:
		amount.Text = value
	case []byte:
		amount.Text = string(value)
	default:
		return fmt.Errorf("an amount scans only text, not %T", source)
	}
	return nil
}

// Document is the struct a jsonb column decodes into.
type Document struct {
	// Note is the document's note.
	Note string `json:"note"`
}
