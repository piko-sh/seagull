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

package gogen

import (
	"go/ast"
	"go/token"
	"strconv"
)

// TableReferences records the static lookup table entries used by a single query file. A
// file builder only writes its own literals, and the package fixes their ordinals in
// stable file and query order.
type TableReferences struct {
	// uses records references to package lookup tables.
	uses []tableUse
}

// tableUse binds a key to the literal that will read its package-wide ordinal.
type tableUse struct {
	// position holds the literal patched with the assigned ordinal.
	position *ast.BasicLit

	// table names the lookup table.
	table string

	// key identifies the referenced entry.
	key string
}

// Index builds a lookup whose ordinal the package assigns when collecting this file.
//
// Takes table (string) which names the generated table.
// Takes key (string) which is the value indexed by the generated Go.
//
// Returns ast.Expr which reads the entry by its planned index.
func (r *TableReferences) Index(table, key string) ast.Expr {
	position := &ast.BasicLit{Kind: token.INT, Value: "0"}
	r.uses = append(r.uses, tableUse{table: table, key: key, position: position})
	return &ast.IndexExpr{X: ast.NewIdent(table), Index: position}
}

// LookupTables holds the descriptors referenced by files of one package in first-use
// order. Its zero value is ready for the package's collection step.
type LookupTables struct {
	// tables indexes lookup tables by name.
	tables map[string]*lookupTable
}

// lookupTable preserves the ordinals assigned to one generated table.
type lookupTable struct {
	// ordinals maps keys to their assigned ordinals.
	ordinals map[string]int

	// keys lists keys in ordinal order.
	keys []string
}

// Collect fixes the indexes for a file and records the entries its helpers must supply.
//
// Takes references (*TableReferences) which holds the file's lookups in builder order.
func (tables *LookupTables) Collect(references *TableReferences) {
	if len(references.uses) == 0 {
		return
	}
	if tables.tables == nil {
		tables.tables = make(map[string]*lookupTable)
	}
	for _, r := range references.uses {
		t := tables.tables[r.table]
		if t == nil {
			t = &lookupTable{ordinals: make(map[string]int), keys: nil}
			tables.tables[r.table] = t
		}
		index, ok := t.ordinals[r.key]
		if !ok {
			index = len(t.keys)
			t.keys = append(t.keys, r.key)
			t.ordinals[r.key] = index
		}
		r.position.Value = strconv.Itoa(index)
	}
}

// Keys returns the values a generated lookup table holds in ordinal order.
//
// Takes name (string) which names the table.
//
// Returns []string which is read-only and empty when no file used the table.
func (tables *LookupTables) Keys(name string) []string {
	if t := tables.tables[name]; t != nil {
		return t.keys
	}
	return nil
}
