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

package goast

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"slices"
)

const (
	// gofmtTabWidth is the tab width gofmt prints with.
	gofmtTabWidth = 8

	// printerNormaliseNumbers asks go/printer to write number literal prefixes and exponents
	// in lower case, as gofmt does. go/format and goimports pass the same unexported mode
	// bit.
	printerNormaliseNumbers printer.Mode = 1 << 30
)

// gofmt formats Go source as format.Source does. When spaced is set, a blank line parts
// every two top-level declarations, written while the file is printed.
//
// A blank line goes before the first comment that starts after the earlier declaration's
// last line, or before the later declaration when no comment does. Declarations a blank
// line already parts are left as they are, and the result stays gofmt-clean.
//
// Takes source ([]byte) which is the Go source.
// Takes spaced (bool) which asks for a blank line between every two declarations.
//
// Returns []byte which is the formatted source.
// Returns error when the source does not parse or print.
func gofmt(source []byte, spaced bool) ([]byte, error) {
	if !spaced {
		return format.Source(source)
	}
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	ast.SortImports(fileSet, file)
	if err := partDeclarations(fileSet.File(file.Package), file); err != nil {
		return nil, err
	}
	var printed bytes.Buffer
	printed.Grow(len(source) + len(file.Decls))
	config := printer.Config{Mode: printer.UseSpaces | printer.TabIndent | printerNormaliseNumbers, Tabwidth: gofmtTabWidth, Indent: 0}
	if err := config.Fprint(&printed, fileSet, file); err != nil {
		return nil, err
	}
	return printed.Bytes(), nil
}

// partDeclarations moves down by one line everything after each two top-level
// declarations no blank line parts, so the printer writes a blank line between them.
//
// The file's line table gains a line that starts at the newline ending the earlier
// declaration's last line. Nothing but that newline lies on the new line, so no token or
// comment moves to another line than the others on its own.
//
// Takes tokens (*token.File) which maps the file's positions to lines, and is changed.
// Takes file (*ast.File) which is the parsed file.
//
// Returns error when the line table cannot take the new lines.
func partDeclarations(tokens *token.File, file *ast.File) error {
	var breaks []int
	for index := 1; index < len(file.Decls); index++ {
		endLine := tokens.Line(file.Decls[index-1].End())
		next := firstAfterLine(tokens, file.Comments, endLine, file.Decls[index].Pos())
		if line := tokens.Line(next); line == endLine+1 {
			breaks = append(breaks, tokens.Offset(tokens.LineStart(line))-1)
		}
	}
	if len(breaks) == 0 {
		return nil
	}
	lines := slices.Concat(tokens.Lines(), breaks)
	slices.Sort(lines)
	if !tokens.SetLines(lines) {
		return fmt.Errorf("spacing declarations: the line table refused %d new lines", len(breaks))
	}
	return nil
}

// firstAfterLine returns where the first comment that starts after a line and before a
// declaration starts, or the declaration's own position when no comment does.
//
// Takes tokens (*token.File) which maps positions to lines.
// Takes comments ([]*ast.CommentGroup) which are the file's comments, in source order.
// Takes line (int) which is the line the previous declaration ends on.
// Takes declaration (token.Pos) which is where the next declaration starts.
//
// Returns token.Pos which is the position.
func firstAfterLine(tokens *token.File, comments []*ast.CommentGroup, line int, declaration token.Pos) token.Pos {
	first, _ := slices.BinarySearchFunc(comments, line+1, func(group *ast.CommentGroup, target int) int {
		return cmp.Compare(tokens.Line(group.Pos()), target)
	})
	if first < len(comments) && comments[first].Pos() < declaration {
		return comments[first].Pos()
	}
	return declaration
}
