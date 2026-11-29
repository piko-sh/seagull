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
package store

import "strings"

type mockShape int

const (
	mockUsers mockShape = iota

	mockCount

	mockProfiles

	mockDocuments

	mockGrouped

	mockCollections

	mockShapes
)

var mockRowCount int

type mockForms struct {
	text func(string) any

	integer func(int64) any

	nullable func(any) any

	document any

	count any

	tags any

	attributes any
}

type mockTable struct {
	columns [mockShapes][]string

	rows [mockShapes][][]any
}

func newMockTable(forms mockForms) *mockTable {
	table := &mockTable{columns: [mockShapes][]string{
		mockUsers:       {"id", "name", "age"},
		mockCount:       {"count"},
		mockProfiles:    {"id", "nickname", "score"},
		mockDocuments:   {"id", "body"},
		mockGrouped:     {"id", "customer", "total", "id", "product", "quantity"},
		mockCollections: {"id", "tags", "attributes"},
	}}
	name, nickname, product := forms.text("Alice"), forms.text("Ally"), forms.text("widget")
	total, quantity := forms.integer(100), forms.integer(2)
	table.rows[mockCount] = [][]any{{forms.count}}
	for index := range runtimeUserCount {
		identifier := int64(runtimeFirstID + index)
		var presentNickname, presentScore any
		if identifier%2 == 1 {
			presentNickname, presentScore = forms.nullable(nickname), forms.nullable(forms.integer(identifier))
		}
		order := int64(runtimeFirstID + index/runtimeItemsPerOrder)
		table.rows[mockUsers] = append(table.rows[mockUsers], []any{identifier, name, forms.integer(int64(runtimeAge(runtimeFirstID + index)))})
		table.rows[mockProfiles] = append(table.rows[mockProfiles], []any{identifier, presentNickname, presentScore})
		table.rows[mockDocuments] = append(table.rows[mockDocuments], []any{identifier, forms.document})
		table.rows[mockGrouped] = append(table.rows[mockGrouped], []any{order, name, total, identifier, product, quantity})
		table.rows[mockCollections] = append(table.rows[mockCollections], []any{identifier, forms.tags, forms.attributes})
	}
	return table
}

func (table *mockTable) result(query string) ([]string, [][]any) {
	shape := mockShapeOf(query)
	rows := table.rows[shape]
	if shape != mockCount {
		rows = rows[:min(mockRowCount, len(rows))]
	}
	return table.columns[shape], rows
}

func mockShapeOf(query string) mockShape {
	list, _ := strings.CutPrefix(query, "SELECT ")
	switch {
	case strings.HasPrefix(list, "COUNT("):
		return mockCount
	case strings.HasPrefix(list, "o.id"):
		return mockGrouped
	case strings.HasPrefix(list, "id, nickname"):
		return mockProfiles
	case strings.HasPrefix(list, "id, body"):
		return mockDocuments
	case strings.HasPrefix(list, "id, tags"):
		return mockCollections
	default:
		return mockUsers
	}
}

func textValue(text string) any {
	return text
}

func wideInteger(integer int64) any {
	return integer
}

func presentValue(value any) any {
	return value
}

func arrangeMock(runtime runtimeCase) {
	mockRowCount = runtime.rows
}
