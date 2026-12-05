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
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strconv"
	"strings"
)

// operators maps each binary and unary operator's spelling to its token.
var operators = map[string]token.Token{
	"+": token.ADD, "-": token.SUB, "*": token.MUL, "/": token.QUO, "%": token.REM,
	"&": token.AND, "|": token.OR, "^": token.XOR, "<<": token.SHL, ">>": token.SHR,
	"&^": token.AND_NOT, "&&": token.LAND, "||": token.LOR, "<-": token.ARROW,
	"==": token.EQL, "!=": token.NEQ, "<": token.LSS, "<=": token.LEQ, ">": token.GTR,
	">=": token.GEQ, "!": token.NOT, "~": token.TILDE,
	"=": token.ASSIGN, ":=": token.DEFINE, "+=": token.ADD_ASSIGN, "-=": token.SUB_ASSIGN,
	"*=": token.MUL_ASSIGN, "/=": token.QUO_ASSIGN, "%=": token.REM_ASSIGN,
	"&=": token.AND_ASSIGN, "|=": token.OR_ASSIGN, "^=": token.XOR_ASSIGN,
	"<<=": token.SHL_ASSIGN, ">>=": token.SHR_ASSIGN, "&^=": token.AND_NOT_ASSIGN,
}

// operator returns the token an operator is spelt as.
//
// Takes spelling (string) which is the operator, such as "==" or "+=".
//
// Returns token.Token which is the operator's token.
//
// Panics when the spelling is not a Go operator. Builders are fixed code, so this is a
// programming error that the generator's tests catch.
func operator(spelling string) token.Token {
	tok, found := operators[spelling]
	if !found {
		panic(fmt.Sprintf("helpergen: unknown operator %q", spelling))
	}
	return tok
}

// id returns an identifier.
//
// Takes name (string) which is the identifier.
//
// Returns *ast.Ident which names it.
func id(name string) *ast.Ident {
	return ast.NewIdent(name)
}

// ids returns identifiers for a comma-separated list of names.
//
// Takes names (string) which lists the names, such as "value, err".
//
// Returns []*ast.Ident which holds one identifier for each name.
func ids(names string) []*ast.Ident {
	parts := strings.Split(names, ",")
	idents := make([]*ast.Ident, 0, len(parts))
	for _, part := range parts {
		idents = append(idents, id(strings.TrimSpace(part)))
	}
	return idents
}

// sel returns a selector chain written with dots, such as "value.Field.Name".
//
// Takes path (string) which is the dotted chain of identifiers.
//
// Returns ast.Expr which is an identifier, or a selector expression for a chain.
func sel(path string) ast.Expr {
	parts := strings.Split(path, ".")
	var expr ast.Expr = id(parts[0])
	for _, part := range parts[1:] {
		expr = &ast.SelectorExpr{X: expr, Sel: id(part)}
	}
	return expr
}

// dot returns a selector on an expression that is not a plain identifier chain.
//
// Takes x (ast.Expr) which is the operand.
// Takes path (string) which is the dotted chain of selected names.
//
// Returns ast.Expr which selects them in turn.
func dot(x ast.Expr, path string) ast.Expr {
	for part := range strings.SplitSeq(path, ".") {
		x = &ast.SelectorExpr{X: x, Sel: id(part)}
	}
	return x
}

// call returns a call expression.
//
// Takes fun (ast.Expr) which is the called function.
// Takes args (...ast.Expr) which are the arguments and any layout markers.
//
// Returns *ast.CallExpr which calls it.
func call(fun ast.Expr, args ...ast.Expr) *ast.CallExpr {
	return &ast.CallExpr{Fun: fun, Args: args}
}

// calls returns a call to a function named by a dotted identifier chain.
//
// Takes path (string) which names the function, such as "strconv.Itoa".
// Takes args (...ast.Expr) which are the arguments and any layout markers.
//
// Returns *ast.CallExpr which calls it.
func calls(path string, args ...ast.Expr) *ast.CallExpr {
	return call(sel(path), args...)
}

// spread marks a call's last argument as spread with "...".
//
// Takes expr (*ast.CallExpr) which is the call.
//
// Returns *ast.CallExpr which is the same call.
func spread(expr *ast.CallExpr) *ast.CallExpr {
	expr.Ellipsis = 1
	return expr
}

// lit returns a basic literal written exactly as given.
//
// Takes kind (token.Token) which is the literal's kind.
// Takes text (string) which is its source text, such as "3_600" or "'\n'".
//
// Returns *ast.BasicLit which is the literal.
func lit(kind token.Token, text string) *ast.BasicLit {
	return &ast.BasicLit{Kind: kind, Value: text}
}

// num returns an integer literal written exactly as given.
//
// Takes text (string) which is its source text.
//
// Returns *ast.BasicLit which is the literal.
func num(text string) *ast.BasicLit {
	return lit(token.INT, text)
}

// str returns an interpreted string literal holding a value.
//
// Takes value (string) which is the string's value.
//
// Returns *ast.BasicLit which quotes it.
func str(value string) *ast.BasicLit {
	return lit(token.STRING, strconv.Quote(value))
}

// char returns a rune literal written exactly as given.
//
// Takes text (string) which is its source text, quotes included.
//
// Returns *ast.BasicLit which is the literal.
func char(text string) *ast.BasicLit {
	return lit(token.CHAR, text)
}

// op returns a binary expression.
//
// Takes x (ast.Expr) which is the left operand.
// Takes spelling (string) which is the operator.
// Takes y (ast.Expr) which is the right operand.
//
// Returns *ast.BinaryExpr which combines them.
func op(x ast.Expr, spelling string, y ast.Expr) *ast.BinaryExpr {
	return &ast.BinaryExpr{X: x, Op: operator(spelling), Y: y}
}

// un returns a unary expression.
//
// Takes spelling (string) which is the operator, such as "!" or "&".
// Takes x (ast.Expr) which is the operand.
//
// Returns *ast.UnaryExpr which applies it.
func un(spelling string, x ast.Expr) *ast.UnaryExpr {
	return &ast.UnaryExpr{Op: operator(spelling), X: x}
}

// star returns a dereference or a pointer type.
//
// Takes x (ast.Expr) which is the operand.
//
// Returns *ast.StarExpr which points through it.
func star(x ast.Expr) *ast.StarExpr {
	return &ast.StarExpr{X: x}
}

// paren returns a parenthesised expression.
//
// Takes x (ast.Expr) which is the operand.
//
// Returns *ast.ParenExpr which encloses it.
func paren(x ast.Expr) *ast.ParenExpr {
	return &ast.ParenExpr{X: x}
}

// index returns an index expression, or an instantiation with several type arguments.
//
// Takes x (ast.Expr) which is the indexed operand.
// Takes indices (...ast.Expr) which are the index or the type arguments.
//
// Returns ast.Expr which indexes it.
func index(x ast.Expr, indices ...ast.Expr) ast.Expr {
	if len(indices) == 1 {
		return &ast.IndexExpr{X: x, Index: indices[0]}
	}
	return &ast.IndexListExpr{X: x, Indices: indices}
}

// slice returns a two- or three-index slice expression, where nil leaves an index out.
//
// Takes x (ast.Expr) which is the sliced operand.
// Takes low (ast.Expr) which is the low index, or nil.
// Takes high (ast.Expr) which is the high index, or nil.
// Takes capacity (ast.Expr) which is the capacity index of a full slice, or nil.
//
// Returns *ast.SliceExpr which slices it.
func slice(x, low, high, capacity ast.Expr) *ast.SliceExpr {
	return &ast.SliceExpr{X: x, Low: low, High: high, Max: capacity, Slice3: capacity != nil}
}

// assert returns a type assertion, where a nil type writes the .(type) of a type switch.
//
// Takes x (ast.Expr) which is the operand.
// Takes asserted (ast.Expr) which is the asserted type, or nil.
//
// Returns *ast.TypeAssertExpr which asserts it.
func assert(x, asserted ast.Expr) *ast.TypeAssertExpr {
	return &ast.TypeAssertExpr{X: x, Type: asserted}
}

// composite returns a composite literal.
//
// Takes literalType (ast.Expr) which is the literal's type, or nil when it is elided.
// Takes elements (...ast.Expr) which are the elements and any layout markers.
//
// Returns *ast.CompositeLit which holds them.
func composite(literalType ast.Expr, elements ...ast.Expr) *ast.CompositeLit {
	return &ast.CompositeLit{Type: literalType, Elts: elements}
}

// kv returns a key-value element of a composite literal.
//
// Takes key (ast.Expr) which is the key.
// Takes value (ast.Expr) which is the value.
//
// Returns *ast.KeyValueExpr which pairs them.
func kv(key, value ast.Expr) *ast.KeyValueExpr {
	return &ast.KeyValueExpr{Key: key, Value: value}
}

// closure returns a function literal.
//
// Takes signature (string) which is its type in Go syntax, such as "func(x int) bool".
// Takes body (...ast.Stmt) which are its statements and any layout markers.
//
// Returns *ast.FuncLit which is the function.
func closure(signature string, body ...ast.Stmt) *ast.FuncLit {
	return &ast.FuncLit{Type: funcType(signature), Body: block(body...)}
}

// typ parses a type written in Go syntax, such as "map[string][]byte".
//
// Takes source (string) which is the type.
//
// Returns ast.Expr which is its syntax tree.
//
// Panics when the source is not a Go expression, since builders are fixed code.
func typ(source string) ast.Expr {
	positions := token.NewFileSet()
	expr, err := parser.ParseExprFrom(positions, "", source, parser.SkipObjectResolution)
	if err != nil {
		panic(fmt.Sprintf("helpergen: type %q: %v", source, err))
	}
	broken := keepLineBreaks(positions, expr)
	clearPositions(expr)
	breakOperators(broken)
	collapseFieldLists(expr)
	return expr
}

// keepLineBreaks turns the line breaks of parsed type text into layout hints. A break
// before a parameter or field is marked at once, and a break after a binary operator, as
// in a long type set, is left for breakOperators to mark once the positions are cleared.
//
// Takes positions (*token.FileSet) which holds the parsed text's positions.
// Takes root (ast.Node) which is the parsed tree.
//
// Returns []*ast.BinaryExpr which lists the expressions that break after the operator.
func keepLineBreaks(positions *token.FileSet, root ast.Node) []*ast.BinaryExpr {
	line := func(position token.Pos) int { return positions.Position(position).Line }
	var broken []*ast.BinaryExpr
	ast.Inspect(root, func(node ast.Node) bool {
		switch parsed := node.(type) {
		case *ast.BinaryExpr:
			if line(parsed.Y.Pos()) > line(parsed.OpPos) {
				broken = append(broken, parsed)
			}
		case *ast.FieldList:
			parsed.List = markFieldBreaks(parsed.List, line)
		}
		return true
	})
	return broken
}

// breakOperators asks for a line break after each expression's operator.
//
// Takes broken ([]*ast.BinaryExpr) which are the expressions.
func breakOperators(broken []*ast.BinaryExpr) {
	for _, expr := range broken {
		wrap(expr)
	}
}

// markFieldBreaks puts a line-break marker before each field that starts on a later line
// than the field before it ends.
//
// Takes fields ([]*ast.Field) which are the parsed fields.
// Takes line (func(token.Pos) int) which gives a position's line.
//
// Returns []*ast.Field which holds the fields and their markers.
func markFieldBreaks(fields []*ast.Field, line func(token.Pos) int) []*ast.Field {
	marked := make([]*ast.Field, 0, len(fields))
	for i, parsed := range fields {
		if i > 0 && line(parsed.Pos()) > line(fields[i-1].End()) {
			marked = append(marked, breakField())
		}
		marked = append(marked, parsed)
	}
	return marked
}

// collapseFieldLists asks for the fields of every struct or interface type in a parsed
// type on one line, as the one-line source they were parsed from has them.
//
// Takes expr (ast.Expr) which is the parsed type.
func collapseFieldLists(expr ast.Expr) {
	ast.Inspect(expr, func(node ast.Node) bool {
		switch fieldsType := node.(type) {
		case *ast.StructType:
			collapseFields(fieldsType.Fields)
		case *ast.InterfaceType:
			collapseFields(fieldsType.Methods)
		}
		return true
	})
}

// collapseFields marks a field list for collapsing, so that an empty struct or interface
// prints as struct{} rather than across two lines.
//
// Takes fields (*ast.FieldList) which is the list.
func collapseFields(fields *ast.FieldList) {
	if fields != nil {
		fields.Opening = hintPosition
	}
}

// funcType parses a function type written in Go syntax, type parameters included.
//
// Takes signature (string) which is the type, such as "func[T any](value T) error".
//
// Returns *ast.FuncType which is its syntax tree.
//
// Panics when the signature is not a function type, since builders are fixed code.
func funcType(signature string) *ast.FuncType {
	source := "package p\n" + strings.Replace(signature, "func", "func _", 1) + "\n"
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, "", source, parser.SkipObjectResolution)
	if err != nil {
		panic(fmt.Sprintf("helpergen: signature %q: %v", signature, err))
	}
	declared, isFunc := file.Decls[0].(*ast.FuncDecl)
	if !isFunc {
		panic(fmt.Sprintf("helpergen: signature %q is not a function", signature))
	}
	broken := keepLineBreaks(positions, declared.Type)
	clearPositions(declared.Type)
	breakOperators(broken)
	collapseFieldLists(declared.Type)
	return declared.Type
}

// exprs returns its arguments as a list, for the lists builders take as one argument.
//
// Takes list (...ast.Expr) which are the expressions.
//
// Returns []ast.Expr which holds them.
func exprs(list ...ast.Expr) []ast.Expr {
	return list
}

// positionType is the type of the position fields clearPositions clears.
var positionType = reflect.TypeFor[token.Pos]()

// clearPositions clears every position in a parsed tree, so that it prints as if built
// node by node. It keeps only a variadic parameter's ellipsis and a type alias's "=",
// whose presence carries meaning.
//
// Takes node (ast.Node) which is the parsed tree, parsed without object resolution.
func clearPositions(node ast.Node) {
	ast.Inspect(node, func(visited ast.Node) bool {
		if visited == nil {
			return false
		}
		element := reflect.ValueOf(visited).Elem()
		for i := range element.NumField() {
			if fieldValue := element.Field(i); fieldValue.Type() == positionType && fieldValue.Int() != 0 {
				fieldValue.SetInt(int64(meaningfulPosition(visited, element.Type().Field(i).Name)))
			}
		}
		return true
	})
}

// meaningfulPosition returns the position a cleared field keeps, hintPosition for a field
// whose presence is part of the syntax and no position otherwise.
//
// Takes node (ast.Node) which holds the field.
// Takes name (string) which is the field's name.
//
// Returns token.Pos which is the position to keep.
func meaningfulPosition(node ast.Node, name string) token.Pos {
	switch node.(type) {
	case *ast.CallExpr:
		if name == "Ellipsis" {
			return hintPosition
		}
	case *ast.TypeSpec:
		if name == "Assign" {
			return hintPosition
		}
	}
	return token.NoPos
}
