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

package diag

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Codes returns the documentation of every diagnostic code in ascending order.
//
// Returns []CodeInfo which is a fresh copy the caller may modify.
func Codes() []CodeInfo {
	return slices.Clone(codeTable)
}

// LookupCode finds the documentation for a diagnostic code.
//
// Takes code (string) which accepts a code such as "Q012", "q12" or "12".
//
// Returns CodeInfo which documents the match, or its zero value when none matches.
// Returns bool which reports whether a code matches.
func LookupCode(code string) (CodeInfo, bool) {
	normalised, ok := normaliseCode(code)
	if !ok {
		return CodeInfo{Code: "", Title: "", Explanation: "", Severity: SeverityError}, false
	}
	index := slices.IndexFunc(codeTable, func(entry CodeInfo) bool { return entry.Code == normalised })
	if index < 0 {
		return CodeInfo{Code: "", Title: "", Explanation: "", Severity: SeverityError}, false
	}
	return codeTable[index], true
}

// normaliseCode formats a diagnostic code with an uppercase Q and at least three digits.
//
// Takes code (string) which supplies decimal digits with optional whitespace around the
// code and an optional Q prefix.
//
// Returns string which is the canonical spelling, or empty if parsing fails.
// Returns bool which reports whether code contains a valid integer after the optional
// prefix.
func normaliseCode(code string) (string, bool) {
	digits := strings.TrimSpace(code)
	if rest, found := strings.CutPrefix(strings.ToUpper(digits), codePrefix); found {
		digits = rest
	}
	if digits == "" || strings.ContainsFunc(digits, func(character rune) bool { return character < '0' || character > '9' }) {
		return "", false
	}
	number, err := strconv.Atoi(digits)
	if err != nil {
		return "", false
	}
	return fmt.Sprintf("%s%03d", codePrefix, number), true
}
