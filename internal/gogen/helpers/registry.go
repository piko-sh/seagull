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

package helpers

import (
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"slices"

	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
)

// specialisedFile holds a parsed helper configured for the generated package.
type specialisedFile struct {
	// fileSet tracks positions in the parsed source.
	fileSet *token.FileSet

	// file holds the parsed helper declarations.
	file *ast.File

	// source contains the specialised source text.
	source []byte

	// needed lists additional imports required by the helper.
	needed []string

	// spaced selects blank lines between declarations.
	spaced bool
}

// Registry owns the specialised declarations of one generated package. Files retain their
// caller's ordering while dependencies can cross file and template boundaries.
type Registry struct {
	// files indexes helper files by name.
	files map[string]*specialisedFile

	// names indexes declarations by name.
	names map[string][]ast.Decl

	// edges maps each declaration to the names it references.
	edges map[ast.Decl]map[string]struct{}

	// public lists externally visible root declarations.
	public []ast.Decl
}

// Declares reports whether a registered helper can declare name, including a helper that
// would become reachable through a newly introduced reference.
//
// Takes name (string) which identifies a package-level declaration.
//
// Returns bool which reports whether a template declares the name.
func (r *Registry) Declares(name string) bool {
	return len(r.names[name]) != 0
}

// References collects names used by reachable helpers, including dependencies supplied by
// other templates.
//
// Takes roots (map[string]struct{}) which names declarations referenced by generated Go.
//
// Returns map[string]struct{} which includes roots and their transitive dependencies.
func (r *Registry) References(roots map[string]struct{}) map[string]struct{} {
	_, names := r.reachable(roots)
	return names
}

// Render materialises the reachable declarations in the original file order.
//
// Takes files ([]gomodel.GeneratedFile) which holds generated files and named helper
// slots.
// Takes roots (map[string]struct{}) which names the helpers used outside the registry.
//
// Returns []gomodel.GeneratedFile which omits files with no reachable declarations.
// Returns error when a helper file fails to format.
func (r *Registry) Render(files []gomodel.GeneratedFile, roots map[string]struct{}) ([]gomodel.GeneratedFile, error) {
	keep, _ := r.reachable(roots)
	output := make([]gomodel.GeneratedFile, 0, len(files))
	for _, file := range files {
		if planned := r.files[file.Name]; planned != nil {
			content, err := planned.render(keep)
			if err != nil {
				return nil, fmt.Errorf("rendering %s: %w", file.Name, err)
			}
			file.Content = content
		}
		if len(file.Content) > 0 {
			output = append(output, file)
		}
	}
	return output, nil
}

// add indexes the actual names and references after a source has been specialised.
//
// Takes name (string) which names the generated helper file.
// Takes file (*specialisedFile) which contains the parsed helper source.
func (r *Registry) add(name string, file *specialisedFile) {
	if r.files == nil {
		r.files = make(map[string]*specialisedFile)
		r.names = make(map[string][]ast.Decl)
		r.edges = make(map[ast.Decl]map[string]struct{})
	}
	r.files[name] = file
	for _, decl := range file.file.Decls {
		if isImport(decl) {
			continue
		}
		names := packageNames(decl)
		if method, ok := decl.(*ast.FuncDecl); ok && method.Recv != nil {
			names = []string{receiverName(method.Recv.List[0].Type)}
		} else if slices.ContainsFunc(names, ast.IsExported) || needsInitialisation(decl) {
			r.public = append(r.public, decl)
		}
		for _, id := range names {
			r.names[id] = append(r.names[id], decl)
		}
		r.edges[decl] = goast.UnqualifiedIdentifiers([]ast.Decl{decl})
	}
}

// isImport reports whether a declaration contains file imports.
//
// Takes decl (ast.Decl) which identifies the declaration to inspect.
//
// Returns bool which reports whether the declaration imports a package.
func isImport(decl ast.Decl) bool {
	general, ok := decl.(*ast.GenDecl)
	return ok && general.Tok == token.IMPORT
}

// receiverName returns the type owning a method, including instantiated receivers.
//
// Takes expression (ast.Expr) which contains the receiver type.
//
// Returns string which names the receiver type, or is empty when it cannot be identified.
func receiverName(expression ast.Expr) string {
	switch t := expression.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverName(t.X)
	case *ast.IndexExpr:
		return receiverName(t.X)
	case *ast.IndexListExpr:
		return receiverName(t.X)
	case *ast.ParenExpr:
		return receiverName(t.X)
	default:
		return ""
	}
}

// needsInitialisation preserves init functions and variable initialisers that can execute
// code. Blank interface assertions keep their original compile-time check.
//
// Takes decl (ast.Decl) which identifies the declaration to inspect.
//
// Returns bool which reports whether initialisation requires the declaration to be kept.
func needsInitialisation(decl ast.Decl) bool {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return d.Name.Name == "init"
	case *ast.GenDecl:
		if d.Tok != token.VAR {
			return false
		}
		return slices.ContainsFunc(d.Specs, initialisedVariable)
	}
	return false
}

// initialisedVariable identifies blank assertions and initialisers with calls.
//
// Takes spec (ast.Spec) which declares the variable.
//
// Returns bool which reports whether the variable has an initializer.
func initialisedVariable(spec ast.Spec) bool {
	value, ok := spec.(*ast.ValueSpec)
	if !ok {
		return false
	}
	if slices.ContainsFunc(value.Names, func(id *ast.Ident) bool { return id.Name == "_" }) {
		return true
	}
	for _, expr := range value.Values {
		for node := range ast.Preorder(expr) {
			if _, ok := node.(*ast.CallExpr); ok {
				return true
			}
		}
	}
	return false
}

// reachable follows references from generated code, public declarations and initialisers.
// A receiver's methods follow its type, including methods in another file.
//
// Takes roots (map[string]struct{}) which lists names needed by the generated package.
//
// Returns map[ast.Decl]bool which marks reachable declarations.
// Returns map[string]struct{} which lists referenced names.
func (r *Registry) reachable(roots map[string]struct{}) (map[ast.Decl]bool, map[string]struct{}) {
	keep := make(map[ast.Decl]bool)
	names := make(map[string]struct{}, len(roots))
	maps.Copy(names, roots)
	pending := slices.Clone(r.public)
	for name := range roots {
		pending = append(pending, r.names[name]...)
	}
	for len(pending) > 0 {
		last := len(pending) - 1
		decl := pending[last]
		pending = pending[:last]
		if keep[decl] {
			continue
		}
		keep[decl] = true
		for name := range r.edges[decl] {
			if _, seen := names[name]; !seen {
				names[name] = struct{}{}
				pending = append(pending, r.names[name]...)
			}
		}
	}
	return keep, names
}
