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

package databasesql

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/dialect/clickhouse"
	"seagull.sh/seagull/internal/dialect/sqlite"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen/generate"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/preset"
	"seagull.sh/seagull/internal/sqllex"
	"seagull.sh/seagull/internal/sqlmodel"
)

func testRequest(packageName string, queries []*sqlmodel.AnalysedQuery, mappings gomodel.GoTypeResolver) *emit.Request {
	settings := preset.Default()
	return &emit.Request{
		Catalogue:         nil,
		Types:             mappings,
		Package:           packageName,
		Dialect:           dialect.Wrap(sqlite.New()).Info(),
		Queries:           queries,
		DirectivePrefixes: preset.Prefixes(settings.Directives).Accepted(),
		Style:             preset.StyleOf(&settings, nil),
	}
}

func preparedRequest(packageName string, queries []*sqlmodel.AnalysedQuery) *emit.Request {
	request := testRequest(packageName, queries, nil)
	request.Naming.Queries = make([]emit.QueryNaming, len(queries))
	for index, query := range queries {
		request.Naming.Queries[index].SQLConstant = strings.ToLower(query.Name)
	}
	return request
}

func emitQueriesFor(ctx context.Context, emitter *Emitter, packageName string, queries []*sqlmodel.AnalysedQuery, mappings gomodel.GoTypeResolver) ([]gomodel.GeneratedFile, error) {
	return emitQueriesForDialect(ctx, emitter, dialect.Wrap(sqlite.New()).Info(), packageName, queries, mappings)
}

func emitQueriesForDialect(ctx context.Context, emitter *Emitter, info dialect.Facts, packageName string, queries []*sqlmodel.AnalysedQuery, mappings gomodel.GoTypeResolver) ([]gomodel.GeneratedFile, error) {
	request := testRequest(packageName, queries, mappings)
	request.Dialect = info
	request.Style.Header = ""
	planned(request)
	files, err := generate.Package(ctx, request, driverFor(emitter, request).driver())
	if err != nil {
		return nil, err
	}
	kept := make([]gomodel.GeneratedFile, 0, len(files))
	for _, file := range files {
		switch {
		case file.Name == "querier.go", file.Name == preparedFile, file.Name == "models.go", strings.HasSuffix(file.Name, "_json.go"):
		default:
			kept = append(kept, file)
		}
	}
	return kept, nil
}

func driverFor(emitter *Emitter, request *emit.Request) *sqlDriver {
	return newSQLDriver(request, new(profileFor(request.Dialect.Drivers, emitter.settings.driver)), false)
}

func findGeneratedFile(t *testing.T, files []gomodel.GeneratedFile, name string) string {
	t.Helper()
	for _, file := range files {
		if file.Name == name {
			return string(file.Content)
		}
	}
	require.Failf(t, "missing generated file", "expected %q in %v", name, fileNames(files))
	return ""
}

func fileNames(files []gomodel.GeneratedFile) []string {
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, file.Name)
	}
	return names
}

func emitClickHouseRequest(t *testing.T, emitter *Emitter, queries ...*sqlmodel.AnalysedQuery) ([]gomodel.GeneratedFile, error) {
	t.Helper()
	request := testRequest("db", queries, defaultMappings())
	request.Catalogue = &sqlmodel.Catalogue{DefaultSchema: "default", Schemas: map[string]*sqlmodel.Schema{}}
	request.Dialect = dialect.Wrap(clickhouse.New()).Info()
	return emitter.Emit(t.Context(), planned(request))
}

func planned(request *emit.Request) *emit.Request {
	for _, query := range request.Queries {
		withTemplate(&request.Dialect, query)
	}
	request.Naming, _ = emitkit.PlanPackage(request, New().Reserve(&request.Dialect, &request.Style), emitkit.StyleNames(&request.Style))
	return request
}

func withTemplate(info *dialect.Facts, query *sqlmodel.AnalysedQuery) *sqlmodel.AnalysedQuery {
	if len(query.Template.Segments) > 0 || query.SQL == "" {
		return query
	}
	tokens, err := sqllex.Tokens(info.Lexical, query.SQL)
	if err != nil {
		return query
	}
	var segments []sqlmodel.SQLSegment
	cursor, ordinal := 0, 0
	for _, token := range tokens {
		if token.Kind != sqllex.KindParameter {
			continue
		}
		ordinal++
		index, typeText := fixtureParameter(query, token.Raw, ordinal)
		if index < 0 {
			continue
		}
		before := query.SQL[cursor:token.Start]
		segment := sqlmodel.SQLSegment{Kind: sqlmodel.SegmentParameter, Parameter: index, TypeText: typeText}
		end := token.End
		upper := strings.ToUpper(strings.TrimRight(before, " "))
		if query.Parameters[index].IsSlice && strings.HasSuffix(upper, "IN (") && strings.HasPrefix(query.SQL[token.End:], ")") {
			operatorStart := len(strings.TrimRight(before, " ")) - len("IN (")
			negated := strings.HasSuffix(strings.TrimRight(upper[:operatorStart], " "), "NOT")
			if negated {
				operatorStart = len(strings.TrimRight(before[:operatorStart], " ")) - len("NOT")
			}
			segment = sqlmodel.SQLSegment{Kind: sqlmodel.SegmentList, Parameter: index, TypeText: typeText, Negated: negated,
				Text: strings.TrimSuffix(before[operatorStart:], "(")}
			before = before[:operatorStart]
			end++
		}
		segments = append(segments, sqlmodel.SQLSegment{Kind: sqlmodel.SegmentText, Text: before}, segment)
		cursor = end
	}
	segments = append(segments, sqlmodel.SQLSegment{Kind: sqlmodel.SegmentText, Text: query.SQL[cursor:]})
	query.Template = sqlmodel.SQLTemplate{Segments: segments}
	return query
}

func fixtureParameter(query *sqlmodel.AnalysedQuery, raw string, ordinal int) (int, string) {
	name, typeText, _ := strings.Cut(strings.Trim(raw, "{}:@$?"), ":")
	digits := strings.TrimLeft(raw, "$?@p")
	for index := range query.Parameters {
		parameter := &query.Parameters[index]
		switch {
		case name != "" && parameter.Name == name:
			return index, typeText
		case digits != "" && strings.Trim(digits, "0123456789") == "" && strconv.Itoa(parameter.Number) == digits:
			return index, ""
		case raw == "?" && parameter.Number == ordinal:
			return index, ""
		}
	}
	if raw == "?" && ordinal <= len(query.Parameters) {
		return ordinal - 1, ""
	}
	return -1, ""
}
