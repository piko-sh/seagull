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
)

// block returns a block of statements.
//
// Takes list (...ast.Stmt) which are the statements and any layout markers.
//
// Returns *ast.BlockStmt which holds them.
func block(list ...ast.Stmt) *ast.BlockStmt {
	return &ast.BlockStmt{List: list}
}

// stmts returns its arguments as a list, for the bodies builders take as one argument.
//
// Takes list (...ast.Stmt) which are the statements and any layout markers.
//
// Returns []ast.Stmt which holds them.
func stmts(list ...ast.Stmt) []ast.Stmt {
	return list
}

// do returns an expression statement.
//
// Takes x (ast.Expr) which is the expression, usually a call.
//
// Returns *ast.ExprStmt which evaluates it.
func do(x ast.Expr) *ast.ExprStmt {
	return &ast.ExprStmt{X: x}
}

// define returns a short variable declaration.
//
// Takes names (string) which lists the declared names, such as "value, err".
// Takes values (...ast.Expr) which are the assigned values.
//
// Returns *ast.AssignStmt which declares them.
func define(names string, values ...ast.Expr) *ast.AssignStmt {
	idents := ids(names)
	lhs := make([]ast.Expr, len(idents))
	for i, ident := range idents {
		lhs[i] = ident
	}
	return &ast.AssignStmt{Lhs: lhs, Tok: token.DEFINE, Rhs: values}
}

// assign returns an assignment, with "=" or an operator such as "+=".
//
// Takes targets ([]ast.Expr) which are the assigned operands.
// Takes spelling (string) which is the assignment operator.
// Takes values (...ast.Expr) which are the assigned values.
//
// Returns *ast.AssignStmt which assigns them.
func assign(targets []ast.Expr, spelling string, values ...ast.Expr) *ast.AssignStmt {
	return &ast.AssignStmt{Lhs: targets, Tok: operator(spelling), Rhs: values}
}

// set returns an assignment of one value with "=".
//
// Takes target (ast.Expr) which is the assigned operand.
// Takes value (ast.Expr) which is the assigned value.
//
// Returns *ast.AssignStmt which assigns it.
func set(target, value ast.Expr) *ast.AssignStmt {
	return assign([]ast.Expr{target}, "=", value)
}

// ret returns a return statement.
//
// Takes results (...ast.Expr) which are the returned values and any layout markers.
//
// Returns *ast.ReturnStmt which returns them.
func ret(results ...ast.Expr) *ast.ReturnStmt {
	return &ast.ReturnStmt{Results: results}
}

// when returns an if statement with no initialiser and no else branch.
//
// Takes cond (ast.Expr) which is the condition.
// Takes body (...ast.Stmt) which are the statements it guards.
//
// Returns *ast.IfStmt which tests it.
func when(cond ast.Expr, body ...ast.Stmt) *ast.IfStmt {
	return &ast.IfStmt{Cond: cond, Body: block(body...)}
}

// branch returns an if statement in full.
//
// Takes init (ast.Stmt) which is the initialiser, or nil.
// Takes cond (ast.Expr) which is the condition.
// Takes body ([]ast.Stmt) which are the statements it guards.
// Takes otherwise (ast.Stmt) which is an else block or else-if statement, or nil.
//
// Returns *ast.IfStmt which tests it.
func branch(init ast.Stmt, cond ast.Expr, body []ast.Stmt, otherwise ast.Stmt) *ast.IfStmt {
	return &ast.IfStmt{Init: init, Cond: cond, Body: block(body...), Else: otherwise}
}

// loop returns a for statement and leaves out nil parts.
//
// Takes init (ast.Stmt) which is the initialiser, or nil.
// Takes cond (ast.Expr) which is the condition, or nil.
// Takes post (ast.Stmt) which is the post statement, or nil.
// Takes body (...ast.Stmt) which are the statements it repeats.
//
// Returns *ast.ForStmt which repeats them.
func loop(init ast.Stmt, cond ast.Expr, post ast.Stmt, body ...ast.Stmt) *ast.ForStmt {
	return &ast.ForStmt{Init: init, Cond: cond, Post: post, Body: block(body...)}
}

// each returns a range statement, which ranges without the key and value when they are
// nil.
//
// Takes key (ast.Expr) which is the key operand, or nil.
// Takes value (ast.Expr) which is the value operand, or nil.
// Takes spelling (string) which is ":=" or "=", or empty when there is no key.
// Takes over (ast.Expr) which is the ranged expression.
// Takes body (...ast.Stmt) which are the statements it repeats.
//
// Returns *ast.RangeStmt which ranges over it.
func each(key, value ast.Expr, spelling string, over ast.Expr, body ...ast.Stmt) *ast.RangeStmt {
	statement := &ast.RangeStmt{Key: key, Value: value, X: over, Body: block(body...)}
	if spelling != "" {
		statement.Tok = operator(spelling)
	}
	return statement
}

// choose returns an expression switch.
//
// Takes init (ast.Stmt) which is the initialiser, or nil.
// Takes tag (ast.Expr) which is the switched value, or nil.
// Takes clauses (...ast.Stmt) which are the case clauses.
//
// Returns *ast.SwitchStmt which selects among them.
func choose(init ast.Stmt, tag ast.Expr, clauses ...ast.Stmt) *ast.SwitchStmt {
	return &ast.SwitchStmt{Init: init, Tag: tag, Body: block(clauses...)}
}

// chooseType returns a type switch.
//
// Takes init (ast.Stmt) which is the initialiser, or nil.
// Takes guard (ast.Stmt) which is the x.(type) expression or its short declaration.
// Takes clauses (...ast.Stmt) which are the case clauses.
//
// Returns *ast.TypeSwitchStmt which selects among them.
func chooseType(init, guard ast.Stmt, clauses ...ast.Stmt) *ast.TypeSwitchStmt {
	return &ast.TypeSwitchStmt{Init: init, Assign: guard, Body: block(clauses...)}
}

// match returns a case clause, which is a default clause when matches is nil.
//
// Takes matches ([]ast.Expr) which are the matched values or types, or nil.
// Takes body (...ast.Stmt) which are the clause's statements.
//
// Returns *ast.CaseClause which is the clause.
func match(matches []ast.Expr, body ...ast.Stmt) *ast.CaseClause {
	return &ast.CaseClause{List: matches, Body: body}
}

// selectStmt builds a select statement.
//
// Takes clauses (...ast.Stmt) which are the communication clauses.
//
// Returns *ast.SelectStmt which holds the clauses in the supplied order.
func selectStmt(clauses ...ast.Stmt) *ast.SelectStmt {
	return &ast.SelectStmt{Body: block(clauses...)}
}

// commClause builds a clause for a select statement.
//
// Takes comm (ast.Stmt) which is the send or receive statement, or nil for default.
// Takes body (...ast.Stmt) which lists the statements run when Go selects the clause.
//
// Returns *ast.CommClause which is a default clause when comm is nil.
func commClause(comm ast.Stmt, body ...ast.Stmt) *ast.CommClause {
	return &ast.CommClause{Comm: comm, Body: body}
}

// jump returns a break or continue statement.
//
// Takes spelling (string) which is "break" or "continue".
// Takes label (string) which is the target label, or empty.
//
// Returns *ast.BranchStmt which jumps.
func jump(spelling, label string) *ast.BranchStmt {
	statement := &ast.BranchStmt{Tok: token.BREAK}
	if spelling == token.CONTINUE.String() {
		statement.Tok = token.CONTINUE
	}
	if label != "" {
		statement.Label = id(label)
	}
	return statement
}

// step returns an increment or decrement statement.
//
// Takes x (ast.Expr) which is the operand.
// Takes spelling (string) which is "++" or "--".
//
// Returns *ast.IncDecStmt which steps it.
func step(x ast.Expr, spelling string) *ast.IncDecStmt {
	statement := &ast.IncDecStmt{X: x, Tok: token.INC}
	if spelling == token.DEC.String() {
		statement.Tok = token.DEC
	}
	return statement
}

// later returns a defer statement.
//
// Takes deferred (*ast.CallExpr) which is the deferred call.
//
// Returns *ast.DeferStmt which defers it.
func later(deferred *ast.CallExpr) *ast.DeferStmt {
	return &ast.DeferStmt{Call: deferred}
}

// send returns a channel send statement.
//
// Takes channel (ast.Expr) which is the channel.
// Takes value (ast.Expr) which is the sent value.
//
// Returns *ast.SendStmt which sends it.
func send(channel, value ast.Expr) *ast.SendStmt {
	return &ast.SendStmt{Chan: channel, Value: value}
}

// local returns a declaration statement.
//
// Takes declaration (*ast.GenDecl) which is the var, const or type declaration.
//
// Returns *ast.DeclStmt which declares it inside a function.
func local(declaration *ast.GenDecl) *ast.DeclStmt {
	return &ast.DeclStmt{Decl: declaration}
}
