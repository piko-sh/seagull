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

package main

import (
	"context"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"strings"

	"seagull.sh/seagull"
	"seagull.sh/seagull/sdk/dialect"
	"seagull.sh/seagull/sdk/dialect/dialect_engine_sqlite"
	"seagull.sh/seagull/sdk/emit"
	"seagull.sh/seagull/sdk/emit/emit_driver_databasesql"
	"seagull.sh/seagull/sdk/emit/emit_kit"
)

const (
	// indexFile is the name of the file the emitter adds.
	indexFile = "query_index.go"

	// infoType is the type the index declares for one query.
	infoType = "QueryInfo"

	// indexVariable is the variable the index declares.
	indexVariable = "QueryIndex"
)

// indexEmitter wraps another emitter and adds query_index.go, a list of every query in
// the package with its method, its command and whether it only reads, for a documentation
// page, metric labels or an admin screen. It passes on every optional interface the
// generator asks the emitter it was given for, adding the names its own file declares to
// the wrapped emitter's reservation.
type indexEmitter struct {
	// base generates the package itself.
	base emit.EmitterPort
}

var (
	_ emit.EmitterPort = (*indexEmitter)(nil)

	_ emit.TypeDefaulterPort = (*indexEmitter)(nil)

	_ emit.ReserverPort = (*indexEmitter)(nil)

	_ emit.CheckerPort = (*indexEmitter)(nil)

	_ emit.NullElementBinderPort = (*indexEmitter)(nil)

	_ emit.NullTypePort = (*indexEmitter)(nil)
)

// Emit generates the wrapped emitter's files and appends the index.
//
// Takes request (*emit.Request) which carries the analysed queries and the style.
//
// Returns []emit.GeneratedFile which holds the wrapped emitter's files and the index.
// Returns error when either cannot be generated.
func (e indexEmitter) Emit(ctx context.Context, request *emit.Request) ([]emit.GeneratedFile, error) {
	files, err := e.base.Emit(ctx, request)
	if err != nil {
		return nil, err
	}
	index, err := queryIndex(request)
	if err != nil {
		return nil, err
	}
	return append(files, index), nil
}

// DefaultTypes passes on the wrapped emitter's type defaults. The generator asks the
// emitter it was given whether it implements emit.TypeDefaulterPort, so without this
// method the wrapper would hide them.
//
// Takes info (*dialect.Facts) which describes the dialect.
//
// Returns seagull.TypeSlots which holds the wrapped emitter's defaults, or none.
func (e indexEmitter) DefaultTypes(info *dialect.Facts) seagull.TypeSlots {
	if defaulter, ok := e.base.(emit.TypeDefaulterPort); ok {
		return defaulter.DefaultTypes(info)
	}
	return seagull.TypeSlots{}
}

// Reserve passes on the names the wrapped emitter's code uses and adds the index's, so
// the naming plan never gives a model, a named type or a query's constant the name
// QueryInfo or QueryIndex, and never names a query file query_index.go.
//
// Takes info (*dialect.Facts) which describes the dialect.
// Takes style (*emit.Style) which holds the style of the generated code.
//
// Returns emit.Reservation which holds the wrapped emitter's names and the index's.
func (e indexEmitter) Reserve(info *dialect.Facts, style *emit.Style) emit.Reservation {
	reservation := emit_kit.ReservationFor(e.base, info, style)
	reservation.Declarations = append(reservation.Declarations, infoType, indexVariable)
	reservation.Files = append(reservation.Files, indexFile)
	return reservation
}

// Check passes on what the wrapped emitter refuses, which the generator reports as
// diagnostics at the query before it emits anything.
//
// Takes request (*emit.Request) which is the request about to be emitted.
//
// Returns []emit.Problem which holds the wrapped emitter's problems, or none.
func (e indexEmitter) Check(request *emit.Request) []emit.Problem {
	if checker, ok := e.base.(emit.CheckerPort); ok {
		return checker.Check(request)
	}
	return nil
}

// BindsNullElements passes on whether the wrapped emitter's driver binds a NULL element
// of an array parameter. Without it the generator would take the wrapper for one that
// does, and give array parameters nullable elements on a driver that panics on them, such
// as DuckDB's.
//
// Takes info (*dialect.Facts) which describes the dialect.
//
// Returns bool which is the wrapped emitter's answer, or true when it gives none.
func (e indexEmitter) BindsNullElements(info *dialect.Facts) bool {
	if binder, ok := e.base.(emit.NullElementBinderPort); ok {
		return binder.BindsNullElements(info)
	}
	return true
}

// DeclaresNullType passes on whether the wrapped emitter declares the generated Null
// type. Without it the generator would take the wrapper for one that does not, and give
// nullable values pointer types instead of Null[T].
//
// Returns bool which is the wrapped emitter's answer, or false when it gives none.
func (e indexEmitter) DeclaresNullType() bool {
	if declarer, ok := e.base.(emit.NullTypePort); ok {
		return declarer.DeclaresNullType()
	}
	return false
}

// queryIndex writes query_index.go. It starts with the style's header, so WriteFiles
// recognises it as generated, and is formatted with go/format. Each query's method is the
// name the naming plan gives it, which the wrapped emitter declares, rather than one
// derived from the query's name.
//
// Takes request (*emit.Request) which carries the package name, queries, naming plan and
// style.
//
// Returns emit.GeneratedFile which is the index.
// Returns error when the source does not format.
func queryIndex(request *emit.Request) (emit.GeneratedFile, error) {
	var source strings.Builder
	fmt.Fprintf(&source, "%s\n\npackage %s\n\n", request.Style.Header, request.Package)
	fmt.Fprintf(&source, "// %s describes one generated query method.\n", infoType)
	fmt.Fprintf(&source, "type %s struct {\n\tName string\n\tMethod string\n\tCommand string\n\tReadOnly bool\n}\n\n", infoType)
	fmt.Fprintf(&source, "// %s lists every query of the package in source order.\n", indexVariable)
	fmt.Fprintf(&source, "var %s = []%s{\n", indexVariable, infoType)
	for index, query := range request.Queries {
		fmt.Fprintf(&source, "\t{Name: %q, Method: %q, Command: %q, ReadOnly: %t},\n",
			query.Name, request.Naming.Queries[index].Method, query.Command, query.ReadOnly)
	}
	source.WriteString("}\n")

	formatted, err := format.Source([]byte(source.String()))
	if err != nil {
		return emit.GeneratedFile{}, fmt.Errorf("formatting %s: %w", indexFile, err)
	}
	return emit.GeneratedFile{Name: indexFile, Content: formatted}, nil
}

// generate runs the generator with the index emitter wrapped around the database/sql
// emitter.
//
// Takes project (fs.FS) which holds db/migrations and db/queries.
//
// Returns *seagull.Result which holds the generated files.
// Returns error when generation fails or a query has an error diagnostic.
func generate(ctx context.Context, project fs.FS) (*seagull.Result, error) {
	emitter := indexEmitter{base: emit_driver_databasesql.New(emit_driver_databasesql.WithPrepared(false))}
	generator, err := seagull.New(dialect_engine_sqlite.New(), seagull.WithEmitter(emitter))
	if err != nil {
		return nil, err
	}
	result, err := generator.Generate(ctx, seagull.Input{
		AnalysisInput: seagull.AnalysisInput{
			Migrations:   project,
			Queries:      nil,
			MigrationDir: "db/migrations",
			QueryDir:     "db/queries",
		},
		Package: "store",
	})
	if err != nil {
		return nil, err
	}
	if err := result.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// run generates the package with the index emitter and prints the files it produced and
// the index itself.
//
// Takes project (fs.FS) which holds db/migrations and db/queries.
// Takes output (io.Writer) which receives the file list and the index.
//
// Returns error when generation fails.
func run(ctx context.Context, project fs.FS, output io.Writer) error {
	result, err := generate(ctx, project)
	if err != nil {
		return err
	}
	for _, file := range result.Files {
		fmt.Fprintln(output, file.Name)
		if file.Name == indexFile {
			fmt.Fprintf(output, "\n%s", file.Content)
		}
	}
	return nil
}
