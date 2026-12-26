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

package pgx

import (
	"go/ast"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen"
	"seagull.sh/seagull/internal/gogen/goast"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// pgxLists is how the generated code writes a slice's list for pgx. Where the dialect
	// has an array form, the list is bound whole as one array.
	pgxLists = emitkit.ListArray
)

var (
	// pgxConnection says how the generated code calls a pgx connection.
	pgxConnection = gogen.Connection{
		ExecResult:         &gomodel.GoType{Composite: nil, Package: importPgconn, Name: "CommandTag"},
		Query:              "Query",
		QueryRow:           "QueryRow",
		Exec:               "Exec",
		Reader:             goast.IdentDB,
		Writer:             goast.IdentDB,
		CountScan:          "",
		NoRows:             gomodel.GoType{Composite: nil, Package: importPgx, Name: "ErrNoRows"},
		RowsAffectedErrors: false,
		ScansNarrowNumbers: false,
		NilSlicesAsNull:    true,
		NativeValues:       false,
		RowIsInterface:     true,
		DirectRowStore:     false,
		NullMethods:        renderNullMethods,
	}

	// contextParameter is the context every DBTX method takes first.
	contextParameter = emitkit.DBTXParameter{
		Name:     goast.IdentCtx,
		Type:     gomodel.GoType{Composite: nil, Package: "context", Name: "Context"},
		Variadic: false,
	}

	// statementParameters are the parameters every DBTX method running a statement takes.
	statementParameters = []emitkit.DBTXParameter{
		contextParameter,
		{Name: "sql", Type: gomodel.GoType{Composite: nil, Package: "", Name: "string"}, Variadic: false},
		{Name: "arguments", Type: gomodel.GoType{Composite: nil, Package: "", Name: "any"}, Variadic: true},
	}

	// pgxQuerier describes the querier of a pgx package, which has one connection, which can
	// be a pool, a connection or a transaction, and transactions begun on it.
	pgxQuerier = emitkit.QuerierSpec{
		Transactions: &emitkit.TransactionSpec{
			Type:      pgxType("Tx"),
			Parameter: "tx",
			Begin:     "Begin",
			Ended:     pgxType("ErrTxClosed"),
			Source: emitkit.DBTXParameter{
				Name:     "pool",
				Type:     gomodel.GoType{Composite: nil, Package: "", Name: identDBTX},
				Variadic: false,
			},
			BeginOptions:    false,
			EndTakesContext: true,
		},
		Connections: emitkit.Connections{Reader: goast.IdentDB, Writer: goast.IdentDB},
		DBTX: []emitkit.DBTXMethod{
			{Name: "Exec", Parameters: statementParameters, Results: []gomodel.GoType{
				{Composite: nil, Package: importPgconn, Name: "CommandTag"}, errorType,
			}},
			{Name: "Query", Parameters: statementParameters, Results: []gomodel.GoType{pgxType("Rows"), errorType}},
			{Name: "QueryRow", Parameters: statementParameters, Results: []gomodel.GoType{pgxType("Row")}},
			{Name: "SendBatch", Parameters: []emitkit.DBTXParameter{
				contextParameter,
				{Name: goast.IdentBatch, Type: pgxType("*Batch"), Variadic: false},
			}, Results: []gomodel.GoType{pgxType("BatchResults")}},
			{Name: "CopyFrom", Parameters: []emitkit.DBTXParameter{
				contextParameter,
				{Name: "tableName", Type: pgxType("Identifier"), Variadic: false},
				{Name: "columnNames", Type: gomodel.GoType{Composite: nil, Package: "", Name: "[]string"}, Variadic: false},
				{Name: "rowSrc", Type: pgxType("CopyFromSource"), Variadic: false},
			}, Results: []gomodel.GoType{{Composite: nil, Package: "", Name: "int64"}, errorType}},
			{Name: "Begin", Parameters: []emitkit.DBTXParameter{contextParameter}, Results: []gomodel.GoType{pgxType("Tx"), errorType}},
		},
		Replica:     false,
		PackageNote: "",
		WrapDBTX:    false,
	}

	// errorType is the built-in error type.
	errorType = gomodel.GoType{Composite: nil, Package: "", Name: identError}
)

// pgxEnums describes the conversions needed for generated enums in containers.
//
// pgx can bind a scalar enum as text, but containers need conversion to ordinary strings
// unless their types have been registered on the connection.
var pgxEnums = gogen.EnumStrings{
	Scan: gogen.EnumSlice | gogen.EnumMap | gogen.EnumNested | gogen.EnumNestedInMap,
	Bind: gogen.EnumSlice | gogen.EnumMap | gogen.EnumNested | gogen.EnumNestedInMap,
}

// pgxBulk selects the row protocol for each bulk query.
//
// Takes info (*dialect.Facts) which supplies the dialect's SQL and binding limits.
// Takes vocabulary (gogen.Vocabulary) which names the generated helpers.
//
// Returns gogen.BulkStrategy which selects the batch and copy paths for pgx.
func pgxBulk(info *dialect.Facts, vocabulary gogen.Vocabulary) gogen.BulkStrategy {
	return gogen.BulkStrategy{
		{Name: "queued multi-row insert", Commands: []sqlmodel.QueryCommand{sqlmodel.QueryCommandBatch}, Statement: gogen.BulkStatementRepeatsRow,
			Eligible: func(query *gogen.Query) bool { return canQueueChunks(query, info) },
			Method: func(query *gogen.Query) (ast.Decl, error) {
				return declaration(buildChunkedBatch(query, vocabulary, info))
			}},
		{
			Name:      "queued rows",
			Commands:  []sqlmodel.QueryCommand{sqlmodel.QueryCommandBatch},
			Eligible:  nil,
			Statement: gogen.BulkStatementAsIs,
			Method:    func(query *gogen.Query) (ast.Decl, error) { return declaration(buildBatchMethod(query, vocabulary)) },
		},
		{
			Name:      "copy protocol",
			Commands:  []sqlmodel.QueryCommand{sqlmodel.QueryCommandCopyFrom},
			Eligible:  nil,
			Statement: gogen.BulkStatementNone,
			Method:    func(query *gogen.Query) (ast.Decl, error) { return declaration(buildCopyFromMethod(query)) },
		},
	}
}

// declaration returns a built method as a declaration, or nil with its error.
//
// Takes method (*ast.FuncDecl) which is the method, or nil.
// Takes err (error) which is why it could not be built.
//
// Returns ast.Decl which is the method, or nil when it could not be built.
// Returns error which is err.
func declaration(method *ast.FuncDecl, err error) (ast.Decl, error) {
	if err != nil {
		return nil, err
	}
	return method, nil
}

// pgxType returns a type of the pgx package.
//
// Takes name (string) which is the type's name, with a * or [] prefix for a pointer or
// slice.
//
// Returns gomodel.GoType which is the type.
func pgxType(name string) gomodel.GoType {
	return gomodel.GoType{Composite: nil, Package: importPgx, Name: name}
}

// pgxDriver describes how a pgx package binds and reads values, including arrays, enums,
// binary overrides and casts to text. It also supplies pgx's batch and copyfrom
// generators.
//
// Takes request (*emit.Request) which supplies the vocabulary the helpers are named in.
//
// Returns *gogen.Driver which describes pgx.
func pgxDriver(request *emit.Request) *gogen.Driver {
	binder := pgxBinder{types: request.Types, vocabulary: gogen.NewVocabulary(request)}
	return &gogen.Driver{
		ConcurrentFiles: true,
		Binds:           binder.rules(),
		ParameterWrap:   nil,
		Capabilities: gogen.Capabilities{
			NativeJSONSettings:     false,
			Reading:                pgxReader{types: request.Types}.ColumnReading,
			ReadsArrayText:         nil,
			ListsAsArrayText:       nil,
			ListsAsJSON:            false,
			Override:               nil,
			Raw:                    nil,
			ConvertingScan:         nil,
			RuntimeArguments:       nil,
			ReadsTextProtocolBytes: false,
			CastsRuntimeFloats:     false,
			DocumentMarshal:        nil,
		},
		Helpers:    binder,
		Bulk:       pgxBulk(&request.Dialect, gogen.NewVocabulary(request)),
		Querier:    pgxQuerier,
		Connection: pgxConnection,
		Lists:      pgxLists,
		Enums:      pgxEnums,
	}
}
