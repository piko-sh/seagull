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

package fault

// FieldError reports one setting a caller gave that the library refuses, named by its Go
// field, so a front end can report it under the name its own users set it by.
type FieldError struct {
	// Err is the sentinel the error wraps, such as ErrInvalidConfig or ErrInvalidPrefix.
	Err error

	// Field names the refused field by its Go name. A nested field is a dotted path, such as
	// Interface.Name, and an element carries its index, such as Arguments[1].
	Field string

	// Rule says what is wrong, written to follow the field's name, such as "is required" or
	// `"maybe" must be null_on_null, never_null or called_on_null`.
	Rule string
}

// Error describes the problem by the field's Go name.
//
// Returns string which is the sentinel's text followed by the description.
func (e *FieldError) Error() string {
	return e.Err.Error() + ": " + e.Describe(e.Field)
}

// Unwrap returns the sentinel the error wraps.
//
// Returns error which is Err.
func (e *FieldError) Unwrap() error {
	return e.Err
}

// Describe describes the problem under the name the caller set the field by, such as a
// configuration file's key.
//
// Takes name (string) which names the field.
//
// Returns string which is the name followed by the rule.
func (e *FieldError) Describe(name string) string {
	return name + " " + e.Rule
}
