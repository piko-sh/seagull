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
	"io/fs"
	"maps"
	"path"
	"slices"
	"sync"

	"seagull.sh/seagull/internal/gomodel"
)

// Sources lazily prepares a fixed directory of helper templates.
//
// Its cache admits only files present in that directory, never names or source text
// supplied by a query. Prepared syntax trees are read-only, and each rendering owns its
// edits and imports.
type Sources struct {
	// load initialises and returns the fixed set of cached source loaders.
	load func() (map[string]func() (*renderer, error), error)
}

// NewSources prepares a helper directory on first use, parsing each file at most once.
//
// Takes files (fs.FS) which contains the immutable helper source files.
// Takes directory (string) which names their directory.
//
// Returns *Sources which can render the files concurrently.
func NewSources(files fs.FS, directory string) *Sources {
	return &Sources{load: sync.OnceValues(func() (map[string]func() (*renderer, error), error) {
		entries, err := fs.ReadDir(files, directory)
		if err != nil {
			return nil, err
		}
		prepared := make(map[string]func() (*renderer, error), len(entries))
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := path.Join(directory, entry.Name())
			prepared[entry.Name()] = sync.OnceValues(func() (*renderer, error) {
				source, err := fs.ReadFile(files, name)
				if err != nil {
					return nil, err
				}
				return newRenderer(source, nil, nil)
			})
		}
		return prepared, nil
	})}
}

// File renders a prepared source as a new file, without sharing mutable render state.
//
// Takes name (string) which names the output file.
// Takes sourceName (string) which names the source within the directory.
// Takes vocabulary (Vocabulary) which names generated identifiers.
// Takes data (*Data) which holds the specialisation values.
//
// Returns gomodel.GeneratedFile which owns its content.
// Returns error when the source cannot be read or the result cannot be rendered.
func (sources *Sources) File(name, sourceName string, vocabulary Vocabulary, data *Data) (gomodel.GeneratedFile, error) {
	prepared, err := sources.load()
	if err != nil {
		return gomodel.GeneratedFile{Name: "", Content: nil}, fmt.Errorf("helper source %s: %w", sourceName, err)
	}
	load, found := prepared[sourceName]
	if !found {
		return gomodel.GeneratedFile{Name: "", Content: nil}, fmt.Errorf("helper source %s: %w", sourceName, fs.ErrNotExist)
	}
	template, err := load()
	if err != nil {
		return gomodel.GeneratedFile{Name: "", Content: nil}, fmt.Errorf("helper source %s: %w", sourceName, err)
	}
	state := *template
	state.vocabulary = vocabulary
	state.data = data
	state.inlined = make(map[string]any)
	if err := state.plan(); err != nil {
		return gomodel.GeneratedFile{Name: "", Content: nil}, fmt.Errorf("rendering %s: %w", name, err)
	}
	specialised, err := parseSpecialised([]byte(state.text(0, len(state.source), nil)), state.imports, spacesDeclarations(vocabulary))
	if err != nil {
		return gomodel.GeneratedFile{}, fmt.Errorf("specialising %s: %w", name, err)
	}
	if r, ok := vocabulary.(interface{ HelperRegistry() *Registry }); ok && r.HelperRegistry() != nil {
		r.HelperRegistry().add(name, specialised)
		return gomodel.GeneratedFile{Name: name, Content: nil}, nil
	}
	content, err := specialised.render(nil)
	if err != nil {
		return gomodel.GeneratedFile{Name: "", Content: nil}, fmt.Errorf("rendering %s: %w", name, err)
	}
	return gomodel.GeneratedFile{Name: name, Content: content}, nil
}

// Filenames lists the templates in the source directory in lexical order.
//
// Returns []string which names the templates.
// Returns error when the directory cannot be read.
func (sources *Sources) Filenames() ([]string, error) {
	files, err := sources.load()
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(files)), nil
}

// Declarations lists the top-level names available before helper renaming.
//
// Methods belong to their receivers. Inlined declarations have no package identifier.
//
// Returns []string which holds the declared identifiers.
// Returns error when a source cannot be read or its directives cannot be interpreted.
func (sources *Sources) Declarations() ([]string, error) {
	files, err := sources.load()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, load := range files {
		r, err := load()
		if err != nil {
			return nil, err
		}
		declared, err := r.declarations()
		if err != nil {
			return nil, err
		}
		names = append(names, declared...)
	}
	return names, nil
}

// declarations collects every package-level declaration that a template can keep.
//
// Returns []string which holds the canonical identifiers.
// Returns error when a declaration's directives cannot be read.
func (r *renderer) declarations() ([]string, error) {
	var names []string
	for _, decl := range r.file.Decls {
		directives, err := parseDirectives(declarationDoc(decl), map[*ast.Comment]bool{})
		if err != nil {
			return nil, err
		}
		if directives.inline == "" {
			names = append(names, packageNames(decl)...)
		}
	}
	return names, nil
}

// packageNames lists the identifiers a declaration introduces at package scope.
//
// Takes declaration (ast.Decl) which is a top-level declaration.
//
// Returns []string which excludes methods and blank identifiers.
func packageNames(declaration ast.Decl) []string {
	switch d := declaration.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil {
			return []string{d.Name.Name}
		}
	case *ast.GenDecl:
		var names []string
		for _, spec := range d.Specs {
			switch n := spec.(type) {
			case *ast.TypeSpec:
				names = append(names, n.Name.Name)
			case *ast.ValueSpec:
				for _, id := range n.Names {
					names = append(names, id.Name)
				}
			}
		}
		return slices.DeleteFunc(names, func(name string) bool { return name == "_" })
	}
	return nil
}
