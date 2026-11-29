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
	"errors"
	"fmt"
	"strconv"
)

const (
	// SubjectNone marks a diagnostic about no one object.
	SubjectNone SubjectKind = iota

	// SubjectColumn is a column, or a name a query reads as one.
	SubjectColumn

	// SubjectRelation is a table, view, common table expression, alias or table-valued
	// function.
	SubjectRelation

	// SubjectFunction is a function a call names.
	SubjectFunction

	// SubjectOperator is an operator between the types of its operands.
	SubjectOperator
)

const (
	// ReasonUnknown means the name was absent from the supplied schema and visible scope.
	ReasonUnknown ResolutionReason = "unknown"

	// ReasonUnmodelled means the definition was supplied but could only be partly analysed.
	ReasonUnmodelled ResolutionReason = "not_modelled"

	// ReasonOpaque means the source determines its columns at execution time.
	ReasonOpaque ResolutionReason = "opaque"

	// ReasonInvalid means the schema identifies the object and why the engine rejects it.
	ReasonInvalid ResolutionReason = "invalid"
)

var (
	// errUnknownSubjectKind identifies a subject kind without a recognised name.
	errUnknownSubjectKind = errors.New("diag: unknown subject kind")

	// subjectKindNames names each declared subject kind, in value order.
	subjectKindNames = [...]string{
		SubjectNone:     "none",
		SubjectColumn:   "column",
		SubjectRelation: "relation",
		SubjectFunction: "function",
		SubjectOperator: "operator",
	}
)

// SubjectKind is the sort of object a diagnostic is about. It travels in JSON and other
// text encodings by name, such as column or relation.
type SubjectKind uint8

// ResolutionReason explains why a name or its columns could not be resolved.
type ResolutionReason string

// Subject is the object a diagnostic is about. A later check reads it to tell whether the
// object was reported already, without reading the message.
type Subject struct {
	// Name is the object's name as the query writes it. An operator's name holds its operand
	// types, as in "+(integer, text)".
	Name string

	// Reason records why resolution failed when the diagnostic concerns an unresolved name.
	Reason ResolutionReason `json:",omitempty"`

	// Kind is the sort of object Name names.
	Kind SubjectKind
}

// Ref copies the subject for a SourceError, returning nil for SubjectNone.
//
// Returns *Subject which is the copy, or nil.
func (subject Subject) Ref() *Subject {
	if subject.Kind == SubjectNone {
		return nil
	}
	return &subject
}

// About returns the subject of a kind and name.
//
// Takes kind (SubjectKind) which is the sort of object.
// Takes name (string) which is its name.
//
// Returns Subject which names the object.
func About(kind SubjectKind, name string) Subject {
	return Subject{Name: name, Kind: kind, Reason: ""}
}

// String returns the kind's name, such as column or relation.
//
// Returns string which is the name, or SubjectKind(n) for an undeclared value.
func (kind SubjectKind) String() string {
	if int(kind) < len(subjectKindNames) {
		return subjectKindNames[kind]
	}
	return "SubjectKind(" + strconv.Itoa(int(kind)) + ")"
}

// MarshalText encodes the kind as its name.
//
// Returns []byte which is the name.
// Returns error which wraps errUnknownSubjectKind for an undeclared value.
func (kind SubjectKind) MarshalText() ([]byte, error) {
	if int(kind) < len(subjectKindNames) {
		return []byte(subjectKindNames[kind]), nil
	}
	return nil, fmt.Errorf("%w: %d", errUnknownSubjectKind, uint8(kind))
}

// UnmarshalText decodes a kind from its name, exactly as MarshalText writes it.
//
// Takes text ([]byte) which is the name.
//
// Returns error which wraps errUnknownSubjectKind for an unknown spelling and leaves the
// kind unchanged.
func (kind *SubjectKind) UnmarshalText(text []byte) error {
	for value, name := range subjectKindNames {
		if string(text) == name {
			*kind = SubjectKind(value)
			return nil
		}
	}
	return fmt.Errorf("%w: %q", errUnknownSubjectKind, text)
}

// IsZero reports whether the kind is SubjectNone, the kind of a diagnostic about no one
// object.
//
// Returns bool which is true for SubjectNone.
func (kind SubjectKind) IsZero() bool {
	return kind == SubjectNone
}
