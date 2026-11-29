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

// Package fuzztyped models typed values and expressions round-tripped through generated
// Go.
//
// A version 15 input chooses one value family, such as floating point with negative zero,
// NaN and infinities, timestamps before 1970 or with nanoseconds, text with NUL, control
// and four-byte characters, DECIMAL(38) extremes or arrays with NULL elements, and the
// values its rows hold. The generated insert, read, filter, join and update methods carry
// them, and every result is compared, kind by kind, with the value the package's own
// per-engine storage and equality rules give. Expression inputs evaluate arithmetic,
// comparison, LIKE, BETWEEN, NULLIF, concatenation and sampled scalar functions with
// several uncast parameters in the select list, WHERE, JOIN, INSERT and UPDATE. Collation
// cases sort an output alias or a source column and bind text on either side of a
// collated comparison, under the native visibility and comparison rules.
package fuzztyped
