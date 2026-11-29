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

package check

import "seagull.sh/seagull/internal/diag"

// reportedSubjects holds the subject of each diagnostic a query had before a pass ran,
// with the diagnostic's code, so the pass asks in constant time whether an object was
// reported already.
type reportedSubjects map[reportedSubject]struct{}

// reportedSubject is a diagnostic code with the object the diagnostic is about.
type reportedSubject struct {
	// code is the diagnostic code.
	code string

	// name is the name written in the query.
	name string

	// kind distinguishes names in different namespaces.
	kind diag.SubjectKind
}

// newReportedSubjects indexes the subjects of a query's diagnostics. A diagnostic about
// no one object is left out.
//
// Takes diagnostics ([]diag.SourceError) which are the diagnostics.
//
// Returns reportedSubjects which answers whether an object was reported already.
func newReportedSubjects(diagnostics []diag.SourceError) reportedSubjects {
	reported := make(reportedSubjects, len(diagnostics))
	for index := range diagnostics {
		diagnostic := &diagnostics[index]
		if diagnostic.Subject == nil || diagnostic.Subject.Kind == diag.SubjectNone {
			continue
		}
		reported[reportedSubject{code: diagnostic.Code, kind: diagnostic.Subject.Kind, name: diagnostic.Subject.Name}] = struct{}{}
	}
	return reported
}

// has reports whether a diagnostic of a code was reported about an object.
//
// Takes code (string) which is the diagnostic code.
// Takes subject (diag.Subject) which is the object.
//
// Returns bool which is true when such a diagnostic exists, and false for the zero
// Subject.
func (reported reportedSubjects) has(code string, subject diag.Subject) bool {
	if subject.Kind == diag.SubjectNone {
		return false
	}
	_, found := reported[reportedSubject{code: code, kind: subject.Kind, name: subject.Name}]
	return found
}
