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

package clickhouse

import (
	"context"
	"fmt"

	"seagull.sh/seagull/internal/diag"
	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/emit/internal/refusal"
	"seagull.sh/seagull/internal/gogen/generate"
	"seagull.sh/seagull/internal/gomodel"
	"seagull.sh/seagull/internal/sqlmodel"
)

const (
	// importDriver is the canonical clickhouse-go/v2 native driver subpackage import path.
	// It is written into generated code only, and this module never imports it at build
	// time.
	importDriver = "github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	// importClickHouse is the clickhouse-go/v2 root package, whose Named wraps each bound
	// parameter. It is written into generated code only.
	importClickHouse = "github.com/ClickHouse/clickhouse-go/v2"

	// importShopspringDecimal is the decimal package clickhouse-go/v2 scans Decimal columns
	// into. It is written into generated code only.
	importShopspringDecimal = "github.com/shopspring/decimal"

	// importMathBig is the standard library package for integers wider than 64 bits.
	importMathBig = "math/big"

	// importTime is the standard library package whose Duration type clickhouse-go reads a
	// Time or Time64 value into.
	importTime = "time"
)

// Emitter implements emit.EmitterPort by generating Go source code targeting the native
// clickhouse-go/v2 driver interface. All code generation uses go/ast node construction
// for deterministic, syntactically valid output.
type Emitter struct{}

var (
	_ emit.EmitterPort = (*Emitter)(nil)

	_ emit.TypeDefaulterPort = (*Emitter)(nil)

	_ emit.CheckerPort = (*Emitter)(nil)

	_ emit.NullTypePort = (*Emitter)(nil)
)

// New creates a new ClickHouse native code emitter.
//
// Returns *Emitter which is ready to emit Go source code.
func New() *Emitter {
	return &Emitter{}
}

// Emit generates a Go package for the native ClickHouse driver.
//
// Emit validates the request before checking driver support. Both failures wrap
// emit.ErrRefused.
//
// Takes request (*emit.Request) which carries the package, schema, queries, type mappings
// and style.
//
// Returns []gomodel.GeneratedFile which holds the generated files.
// Returns error when the request is refused, or Check finds an error problem, either
// wrapping emit.ErrRefused, or when code emission fails.
func (emitter *Emitter) Emit(ctx context.Context, request *emit.Request) ([]gomodel.GeneratedFile, error) {
	return refusal.Emit(ctx, request, emitter.preparePackage)
}

// PreparerFor supplies the package preparer when this emitter owns the Check and Emit
// calls. An outer emitter embedding it may override either public method.
//
// Takes owner (emit.EmitterPort) which receives calls from the pipeline.
//
// Returns emit.PackagePreparer which is nil when another emitter owns the calls.
func (emitter *Emitter) PreparerFor(owner emit.EmitterPort) emit.PackagePreparer {
	if owner != emitter {
		return nil
	}
	return emitter.preparePackage
}

// Check reports requests that the native ClickHouse driver cannot implement.
//
// Checks cover command results, batch shapes, unsupported nested values, driver decoding
// failures and values whose type nests deeper than generated code follows.
//
// Takes request (*emit.Request) which is the request about to be emitted. Check does not
// change it.
//
// Returns []emit.Problem which holds the problems, or nil when there are none.
func (*Emitter) Check(request *emit.Request) []emit.Problem {
	problems := emitkit.CheckTypeDepth(request)
	for _, query := range request.Queries {
		problems = append(problems, commandProblems(request, query)...)
		problems = append(problems, documentMapProblems(query)...)
		problems = append(problems, nativeEnums.Problems(request, query, nativeLists, nativeDriverName)...)
		if appendsColumns(query) {
			problems = append(problems, nativeBatchEnums.Problems(request, query, nativeLists, nativeDriverName)...)
			problems = append(problems, appendProblems(query)...)
		}
	}
	return problems
}

// DefaultTypes returns ClickHouse defaults for decimals, wide integers and temporal
// values.
//
// Returns gomodel.TypeSlots which holds the native driver's slot defaults.
func (*Emitter) DefaultTypes(_ *dialect.Facts) gomodel.TypeSlots {
	decimal := gomodel.TypeSlot{
		NotNull:  gomodel.GoType{Composite: nil, Package: importShopspringDecimal, Name: "Decimal"},
		Nullable: gomodel.GoType{Composite: nil, Package: importShopspringDecimal, Name: "*Decimal"},
	}
	bigInteger := gomodel.GoType{Composite: nil, Package: importMathBig, Name: "*Int"}
	duration := gomodel.TypeSlot{
		NotNull:  gomodel.GoType{Composite: nil, Package: importTime, Name: "Duration"},
		Nullable: gomodel.GoType{Composite: nil, Package: importTime, Name: "*Duration"},
	}
	return gomodel.TypeSlots{
		Decimal:      decimal,
		Money:        decimal,
		BigInt:       gomodel.TypeSlot{NotNull: bigInteger, Nullable: bigInteger},
		JSON:         gomodel.TypeSlot{},
		JSONScanInto: gomodel.TypeSlot{},
		Interval:     gomodel.TypeSlot{},
		TimeOfDay:    duration,
		IPAddress:    gomodel.TypeSlot{},
		Map:          gomodel.TypeSlot{},
		Struct:       gomodel.TypeSlot{},
		Enum:         gomodel.TypeSlot{},
	}
}

// DeclaresNullType reports that the emitter declares the generated Null type and reads
// and binds nullable values as it.
//
// Returns bool which is always true.
func (*Emitter) DeclaresNullType() bool {
	return true
}

// preparePackage checks the request and binds its writer to the selected driver.
//
// Takes request (*emit.Request) which is the package to generate.
//
// Returns emit.PreparedPackage which holds the request's problems and its writer.
func (emitter *Emitter) preparePackage(request *emit.Request) emit.PreparedPackage {
	return emit.PreparedPackage{
		Problems: emitter.Check(request),
		Write: func(ctx context.Context) ([]gomodel.GeneratedFile, error) {
			return generate.Package(ctx, request, newNativeDriver(request).driver())
		},
	}
}

// commandProblems returns the problems the native driver has with a query's command.
//
// These include execrows or execresult commands, whose results it does not report, a
// batch whose VALUES row cannot be repeated per row or binds more named values than one
// statement holds, and a copyfrom whose rows cannot be appended as columns.
//
// Takes request (*emit.Request) which describes the dialect. commandProblems does not
// change it.
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns []emit.Problem which holds the problems, or nil when there are none.
func commandProblems(request *emit.Request, query *sqlmodel.AnalysedQuery) []emit.Problem {
	var returns string
	switch query.Command {
	case sqlmodel.QueryCommandBatch:
		if query.Complete {
			return []emit.Problem{{
				Query: query,
				Code:  diag.CodeEmitterUnsupported,
				Message: "command: batch with complete: true compares the number of rows the statements changed, which the " +
					"native ClickHouse driver does not report; leave complete out",
				Severity: diag.SeverityError,
			}}
		}
		if appendsColumns(query) {
			return emitkit.CheckBatch(query, emitkit.BatchRows)
		}
		return emitkit.CheckBatch(query, emitkit.BatchRows, emitkit.BindLimit{
			Form: request.Dialect.Placeholders.Execution, Limit: batchLimit(&request.Dialect),
		})
	case sqlmodel.QueryCommandCopyFrom:
		return emitkit.CheckBatch(query, emitkit.BatchColumns)
	case sqlmodel.QueryCommandExecRows:
		returns = "returns the number of rows the statement changed"
	case sqlmodel.QueryCommandExecResult:
		returns = "returns the sql.Result counting the rows the statement changed"
	default:
		return nil
	}
	return []emit.Problem{{
		Query: query,
		Code:  diag.CodeEmitterUnsupported,
		Message: fmt.Sprintf("command: %s %s, which the native ClickHouse driver does not report, since its Exec "+
			"returns only an error; use command: exec", query.Command, returns),
		Severity: diag.SeverityError,
	}}
}

// appendsColumns reports whether the generated method of a query appends its rows to a
// native batch column by column. It does for a copyfrom, and for a batch whose VALUES row
// is lone placeholders.
//
// Takes query (*sqlmodel.AnalysedQuery) which is the query.
//
// Returns bool which is true when the query's values are appended as columns.
func appendsColumns(query *sqlmodel.AnalysedQuery) bool {
	switch query.Command {
	case sqlmodel.QueryCommandCopyFrom:
		return true
	case sqlmodel.QueryCommandBatch:
		_, columns := emitkit.RowColumns(query)
		return columns
	default:
		return false
	}
}

// bindsParameters reports whether any query binds a parameter through clickhouse.Named,
// and so needs the generated value helper. A copyfrom query, and a batch query whose
// VALUES row is one placeholder per column, append typed values to a columnar batch
// instead, so they need none.
//
// Takes queries ([]*sqlmodel.AnalysedQuery) which are the analysed queries.
//
// Returns bool which is true when the value helper is needed.
func bindsParameters(queries []*sqlmodel.AnalysedQuery) bool {
	for _, query := range queries {
		if len(query.Parameters) == 0 {
			continue
		}
		if _, columns := emitkit.RowColumns(query); columns && query.Command == sqlmodel.QueryCommandBatch {
			continue
		}
		if query.Command == sqlmodel.QueryCommandCopyFrom {
			continue
		}
		return true
	}
	return false
}
