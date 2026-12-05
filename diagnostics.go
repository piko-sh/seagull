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

package seagull

import (
	"io"

	"seagull.sh/seagull/internal/diag"
)

const (
	// SeverityError marks a diagnostic that prevents code generation. Result.Err and
	// Report.Err return a *DiagnosticsError while one is present.
	SeverityError = diag.SeverityError

	// SeverityWarning marks a potential problem that does not block generation.
	SeverityWarning = diag.SeverityWarning

	// SeverityHint marks a suggestion for improvement.
	SeverityHint = diag.SeverityHint
)

// CodeInfo documents one diagnostic code, giving its title, the severity it is normally
// reported with and a Markdown explanation of its cause and fix. Codes lists every one
// and LookupCode finds one, as the sgl explain command does.
type CodeInfo = diag.CodeInfo

// Presentation is one diagnostic laid out for display, with a header, the quoted source
// line with carets under the span, and a help line. Present fills it and WriteText prints
// it, and other renderers, such as an HTML panel, can lay the same fields out their own
// way.
type Presentation = diag.Presentation

// SourceOrigin identifies the input that owns a diagnostic filename.
type SourceOrigin = diag.SourceOrigin

const (
	// OriginUnspecified identifies a diagnostic with no known source file.
	OriginUnspecified = diag.OriginUnspecified

	// OriginMigration identifies a file in the migration input.
	OriginMigration = diag.OriginMigration

	// OriginQuery identifies a file in the query input.
	OriginQuery = diag.OriginQuery

	// OriginSchema identifies a name supplied by a declared or live schema source.
	OriginSchema = diag.OriginSchema
)

// SourceError is one diagnostic mapped back to the SQL file it concerns, with a stable
// code such as "Q001" (one of the Code constants), a severity, a message, an optional
// suggestion and the line and column span.
//
// Result.Diagnostics, Report.Diagnostics and the second result of Generator.Catalogue
// hold them. Present lays one out for display, WriteText prints it, and LookupCode
// documents its code.
type SourceError = diag.SourceError

// ErrorSeverity classifies a diagnostic as SeverityError, SeverityWarning or
// SeverityHint. It travels in JSON and other text encodings by name, as error, warning or
// hint.
type ErrorSeverity = diag.ErrorSeverity

// Codes returns the documentation of every diagnostic code in ascending order.
//
// Returns []CodeInfo which is a fresh copy the caller may modify.
func Codes() []CodeInfo {
	return diag.Codes()
}

// LookupCode returns the documentation of one diagnostic code.
//
// Takes code (string) which names the code in any case and with or without the leading
// letter and zero padding, such as "Q012", "q012", "Q12" or "12".
//
// Returns CodeInfo which documents the code.
// Returns bool which is false when no code matches.
func LookupCode(code string) (CodeInfo, bool) {
	return diag.LookupCode(code)
}

// Present lays a diagnostic out for display.
//
// The caller supplies the display path and source line, and no files are read. Lines
// longer than 160 runes are clipped to a window of at most 160 runes around the span.
// Clipping preserves rune boundaries and marks omitted text with "...".
//
// Takes diagnostic (SourceError) which is the diagnostic.
// Takes display (string) which is the path to show for diagnostic.Filename, or empty.
// Takes sourceLine (string) which is the text of line diagnostic.Line, or empty when it
// is unavailable.
//
// Returns Presentation which holds the parts to print.
func Present(diagnostic SourceError, display string, sourceLine string) Presentation {
	return diag.Present(diagnostic, display, sourceLine)
}

// WriteText prints presentations for a terminal, one block each, separated by a blank
// line.
//
//	db/queries/tasks.sql:3:8: error[Q001]: unknown column "tilte"
//	   |
//	 3 | SELECT tilte FROM tasks
//	   |        ^^^^^
//	help: did you mean "title"?
//
// A presentation without a source line prints the header and the help line only. Each
// block is written as soon as it is laid out, so the text of every block is never held at
// once, and writing stops at the first error.
//
// Takes w (io.Writer) which receives the text.
// Takes items ([]Presentation) which are printed in order.
//
// Returns error when writing fails.
func WriteText(w io.Writer, items []Presentation) error {
	return diag.WriteText(w, items)
}

// DidYouMean phrases a suggestion as the question a diagnostic's message and help line
// ask, such as `did you mean "title"?`, so every producer and renderer words it alike.
//
// Takes suggestion (string) which is the suggested name or value.
//
// Returns string which is the question.
func DidYouMean(suggestion string) string {
	return diag.DidYouMean(suggestion)
}
