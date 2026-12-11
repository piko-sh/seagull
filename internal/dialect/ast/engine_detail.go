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

package ast

// EngineDetail holds the dialect's engine-specific statement data.
type EngineDetail interface {
	// EngineDetail marks the type as engine-specific detail.
	EngineDetail()
}

// FullTextSearch records the columns that need a matching full-text index.
type FullTextSearch struct {
	// Query identifies the query that reads the columns, or is nil if unspecified.
	Query *RawQueryAnalysis

	// Columns are the columns the search names, in order.
	Columns []ColumnReference
}

// FullTextSearcher exposes recorded full-text searches.
type FullTextSearcher interface {
	// FullTextSearches lists the query's full-text searches.
	//
	// Returns []FullTextSearch which shares the recorded searches in query order.
	FullTextSearches() []FullTextSearch
}

// IndexHint records the indexes named by a hint on a table reference.
type IndexHint struct {
	// Query identifies the query that names the table, or is nil if unspecified.
	Query *RawQueryAnalysis

	// Clause holds the hint keywords used in diagnostics, such as USE INDEX.
	Clause string

	// Table is the table the hint follows.
	Table TableReference

	// Names are the index names the hint gives, in order.
	Names []string

	// CommonTablesRefused reports whether the engine rejects index hints on a CTE.
	CommonTablesRefused bool

	// ViewsIgnored reports whether the engine ignores hints on views.
	ViewsIgnored bool
}

// IndexHinter exposes recorded index hints.
type IndexHinter interface {
	// IndexHints lists the query's index hints.
	//
	// Returns []IndexHint which shares the recorded hints in query order.
	IndexHints() []IndexHint
}
