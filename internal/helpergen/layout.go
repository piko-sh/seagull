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

package helpergen

import (
	"go/ast"
	"go/token"
	"reflect"
)

// Layout hints.
//
// go/printer lays out a syntax tree built without positions on as few lines as it can, so
// every list stays on one line and no blank line parts two statements. The renderer
// copies a template's layout into the generated packages, so the builders say where a
// list breaks and where a blank line belongs, in two ways:
//
//   - Marker nodes stand in a list before the element they apply to. The markers blank,
//     blankField and blankSpec ask for a blank line, nl and breakField for a line break
//     and gap for both. Markers are removed before the tree is printed.
//   - A position of 1 in a field go/printer reads as a closing bracket's or an operator's
//     position asks for a line break there. The lines builder sets it on a composite
//     literal's closing brace or a call's closing parenthesis, and wrap sets it on a
//     binary expression's operator.
//
// After printing, the text is parsed again, each built node is paired with the node it
// printed as, and the hinted line breaks are written into the text before it is
// formatted.

// hintPosition marks a position field as a layout hint.
const hintPosition token.Pos = 1

// hint holds the layout asked of one node.
type hint struct {
	// directives holds the directive comments written above the node.
	directives []string

	// blankBefore asks for a blank line before the node.
	blankBefore bool

	// breakBefore asks for a line break before the node.
	breakBefore bool

	// breakClose asks for a line break before the node's closing bracket.
	breakClose bool

	// breakOperator asks for a line break after the node's binary operator.
	breakOperator bool

	// collapse asks for a block's statements or a field list's fields on one line.
	collapse bool
}

// hints maps each built node to the layout asked of it.
type hints map[ast.Node]hint

// blank returns a marker asking for a blank line before the next statement.
//
// Returns ast.Stmt which is the marker.
func blank() ast.Stmt {
	return &ast.EmptyStmt{Implicit: true}
}

// breakField returns a marker asking for a line break, without a blank line, before the
// next field or parameter.
//
// Returns *ast.Field which is the marker.
func breakField() *ast.Field {
	return &ast.Field{Type: &ast.BadExpr{}}
}

// blankSpec returns a marker asking for a blank line before the next spec.
//
// Returns ast.Spec which is the marker.
func blankSpec() ast.Spec {
	return &ast.ValueSpec{}
}

// nl returns a marker asking for a line break before the next expression of a list.
//
// Returns ast.Expr which is the marker.
func nl() ast.Expr {
	return &ast.BadExpr{}
}

// lines asks for a composite literal's or a call's closing bracket on its own line, as a
// list written one element to a line has it.
//
// Takes node (T) which is a *ast.CompositeLit or a *ast.CallExpr.
//
// Returns T which is the same node.
//
// Panics when node is neither a *ast.CompositeLit nor a *ast.CallExpr.
func lines[T ast.Expr](node T) T {
	switch expr := any(node).(type) {
	case *ast.CompositeLit:
		expr.Rbrace = hintPosition
	case *ast.CallExpr:
		expr.Rparen = hintPosition
	default:
		panic("helpergen: lines applies to composite literals and calls")
	}
	return node
}

// inline asks for a function's body on one line, as a short body written on one line has
// it.
//
// Takes node (T) which is a *ast.FuncLit or a *ast.FuncDecl.
//
// Returns T which is the same node.
//
// Panics when node is neither a *ast.FuncLit nor a *ast.FuncDecl, or has no body.
func inline[T ast.Node](node T) T {
	switch declared := any(node).(type) {
	case *ast.FuncLit:
		declared.Body.Lbrace = hintPosition
	case *ast.FuncDecl:
		declared.Body.Lbrace = hintPosition
	default:
		panic("helpergen: inline applies to functions")
	}
	return node
}

// wrap asks for a line break after a binary expression's operator.
//
// Takes expr (*ast.BinaryExpr) which is the expression.
//
// Returns *ast.BinaryExpr which is the same expression.
func wrap(expr *ast.BinaryExpr) *ast.BinaryExpr {
	expr.OpPos = hintPosition
	return expr
}

// collectHints removes the layout markers from a tree and clears its hint positions,
// recording the layout they ask for.
//
// Takes root (ast.Node) which is the built tree.
//
// Returns hints which holds the layout asked of each node.
func collectHints(root ast.Node) hints {
	found := make(hints)
	ast.Inspect(root, func(node ast.Node) bool {
		found.collectLists(node)
		found.collectPositions(node)
		found.collectDirectives(node)
		return true
	})
	return found
}

// collectDirectives moves a declaration's or spec's directive comments into its hint, so
// that they are written above it rather than left to go/printer, which places the doc
// comments of a tree without positions at the end of the line before.
//
// Takes node (ast.Node) which is the visited node.
func (found hints) collectDirectives(node ast.Node) {
	var doc **ast.CommentGroup
	switch declared := node.(type) {
	case *ast.FuncDecl:
		doc = &declared.Doc
	case *ast.GenDecl:
		doc = &declared.Doc
	case *ast.ValueSpec:
		doc = &declared.Doc
	case *ast.TypeSpec:
		doc = &declared.Doc
	}
	if doc == nil || *doc == nil {
		return
	}
	var texts []string
	for _, comment := range (*doc).List {
		texts = append(texts, comment.Text)
	}
	*doc = nil
	found.update(node, func(h *hint) { h.directives = texts })
}

// collectLists removes the markers from the lists a node holds.
//
// Takes node (ast.Node) which is the visited node.
func (found hints) collectLists(node ast.Node) {
	switch list := node.(type) {
	case *ast.BlockStmt:
		list.List = stripMarkers(found, list.List, statementMarker)
	case *ast.CaseClause:
		list.Body = stripMarkers(found, list.Body, statementMarker)
		list.List = stripMarkers(found, list.List, expressionMarker)
	case *ast.FieldList:
		list.List = stripMarkers(found, list.List, fieldMarker)
	case *ast.GenDecl:
		list.Specs = stripMarkers(found, list.Specs, specMarker)
	case *ast.CompositeLit:
		list.Elts = stripMarkers(found, list.Elts, expressionMarker)
	case *ast.CallExpr:
		list.Args = stripMarkers(found, list.Args, expressionMarker)
	case *ast.ReturnStmt:
		list.Results = stripMarkers(found, list.Results, expressionMarker)
	case *ast.AssignStmt:
		list.Rhs = stripMarkers(found, list.Rhs, expressionMarker)
	case *ast.ValueSpec:
		list.Values = stripMarkers(found, list.Values, expressionMarker)
	}
}

// collectPositions records and clears a node's hint positions.
//
// Takes node (ast.Node) which is the visited node.
func (found hints) collectPositions(node ast.Node) {
	switch expr := node.(type) {
	case *ast.CompositeLit:
		found.take(expr, &expr.Rbrace, func(h *hint) { h.breakClose = true })
	case *ast.CallExpr:
		found.take(expr, &expr.Rparen, func(h *hint) { h.breakClose = true })
	case *ast.BinaryExpr:
		found.take(expr, &expr.OpPos, func(h *hint) { h.breakOperator = true })
	case *ast.BlockStmt:
		found.take(expr, &expr.Lbrace, func(h *hint) { h.collapse = true })
	case *ast.FieldList:
		found.take(expr, &expr.Opening, func(h *hint) { h.collapse = true })
	}
}

// take records the hint a position field holds, and clears the field.
//
// Takes node (ast.Node) which holds the field.
// Takes position (*token.Pos) which is the field.
// Takes change (func(*hint)) which sets the layout the hint asks for.
func (found hints) take(node ast.Node, position *token.Pos, change func(*hint)) {
	if *position == hintPosition {
		found.update(node, change)
		*position = token.NoPos
	}
}

// update changes the hint recorded for a node.
//
// Takes node (ast.Node) which is the node.
// Takes change (func(*hint)) which sets the asked layout.
func (found hints) update(node ast.Node, change func(*hint)) {
	current := found[node]
	change(&current)
	found[node] = current
}

// marker reports whether a list element is a layout marker, and what it asks for.
type marker[T any] func(element T) (isMarker, blankLine bool)

// statementMarker reads a statement list's markers.
//
// Takes element (ast.Stmt) which is the element.
//
// Returns isMarker (bool) which is true for a marker.
// Returns blankLine (bool) which is true when it asks for a blank line.
func statementMarker(element ast.Stmt) (isMarker, blankLine bool) {
	_, isEmpty := element.(*ast.EmptyStmt)
	return isEmpty, isEmpty
}

// fieldMarker reads a field list's markers.
//
// Takes element (*ast.Field) which is the element.
//
// Returns isMarker (bool) which is true for a marker.
// Returns blankLine (bool) which is true when it asks for a blank line.
func fieldMarker(element *ast.Field) (isMarker, blankLine bool) {
	_, isBreak := element.Type.(*ast.BadExpr)
	return isBreak, false
}

// specMarker reads a spec list's markers.
//
// Takes element (ast.Spec) which is the element.
//
// Returns isMarker (bool) which is true for a marker.
// Returns blankLine (bool) which is true when it asks for a blank line.
func specMarker(element ast.Spec) (isMarker, blankLine bool) {
	spec, isValue := element.(*ast.ValueSpec)
	empty := isValue && len(spec.Names) == 0
	return empty, empty
}

// expressionMarker reads an expression list's markers.
//
// Takes element (ast.Expr) which is the element.
//
// Returns isMarker (bool) which is true for a marker.
// Returns blankLine (bool) which is true when it asks for a blank line.
func expressionMarker(element ast.Expr) (isMarker, blankLine bool) {
	_, isBad := element.(*ast.BadExpr)
	return isBad, false
}

// stripMarkers removes a list's markers, recording each as a hint on the element that
// follows it.
//
// Takes found (hints) which receives the hints.
// Takes list ([]T) which is the list.
// Takes read (marker[T]) which reads its markers.
//
// Returns []T which holds the list without its markers.
func stripMarkers[T ast.Node](found hints, list []T, read marker[T]) []T {
	kept := list[:0]
	var pending hint
	for _, element := range list {
		isMarker, blankLine := read(element)
		if isMarker {
			pending.breakBefore = true
			pending.blankBefore = pending.blankBefore || blankLine
			continue
		}
		if pending.breakBefore {
			found.update(element, func(h *hint) {
				h.breakBefore = true
				h.blankBefore = h.blankBefore || pending.blankBefore
			})
			pending = hint{}
		}
		kept = append(kept, element)
	}
	return kept
}

// pairNodes pairs each node of a built tree with the node it printed as.
//
// Takes built (ast.Node) which is the built tree.
// Takes printed (ast.Node) which is the tree parsed from its printed text.
//
// Returns map[ast.Node]ast.Node which maps each built node to its printed node.
//
// Panics when the trees differ in shape, which means the printed text does not parse back
// into the tree it was printed from.
func pairNodes(built, printed ast.Node) map[ast.Node]ast.Node {
	builtNodes, printedNodes := preorder(built), preorder(printed)
	if len(builtNodes) != len(printedNodes) {
		panic("helpergen: printed template does not parse back into its tree")
	}
	pairs := make(map[ast.Node]ast.Node, len(builtNodes))
	for i, node := range builtNodes {
		if reflect.TypeOf(node) != reflect.TypeOf(printedNodes[i]) {
			panic("helpergen: printed template does not parse back into its tree")
		}
		pairs[node] = printedNodes[i]
	}
	return pairs
}

// preorder lists a tree's nodes in the order ast.Inspect visits them, leaving out
// comments.
//
// Takes root (ast.Node) which is the tree.
//
// Returns []ast.Node which lists its nodes.
func preorder(root ast.Node) []ast.Node {
	var nodes []ast.Node
	ast.Inspect(root, func(node ast.Node) bool {
		switch node.(type) {
		case nil, *ast.CommentGroup, *ast.Comment:
			return false
		}
		nodes = append(nodes, node)
		return true
	})
	return nodes
}
