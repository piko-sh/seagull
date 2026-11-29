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
	"context"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/internal/refusal"
	"seagull.sh/seagull/internal/gogen/generate"
	"seagull.sh/seagull/internal/gomodel"
)

const (
	// identDBTX is the generated DBTX interface identifier.
	identDBTX = "DBTX"

	// identError is the built-in error type identifier used in generated return signatures.
	identError = "error"

	// importPgx is the canonical pgx/v5 module import path.
	importPgx = "github.com/jackc/pgx/v5"

	// importPgconn is the canonical pgconn module import path.
	importPgconn = "github.com/jackc/pgx/v5/pgconn"
)

// Emitter implements emit.EmitterPort by generating Go source code targeting the pgx/v5
// runtime. All code generation uses go/ast node construction for deterministic,
// syntactically valid output.
type Emitter struct{}

var (
	_ emit.EmitterPort = (*Emitter)(nil)

	_ emit.TypeDefaulterPort = (*Emitter)(nil)
)

// New creates a new pgx code emitter.
//
// Returns *Emitter which is ready to emit Go source code.
func New() *Emitter {
	return &Emitter{}
}

// DefaultTypes returns the pgx default mapping for intervals.
//
// Returns gomodel.TypeSlots which holds the Interval slot.
func (*Emitter) DefaultTypes(_ *dialect.Facts) gomodel.TypeSlots {
	duration := gomodel.GoType{Composite: nil, Package: "time", Name: "Duration"}
	return gomodel.TypeSlots{
		Decimal:      gomodel.TypeSlot{},
		Money:        gomodel.TypeSlot{},
		BigInt:       gomodel.TypeSlot{},
		JSON:         gomodel.TypeSlot{},
		JSONScanInto: gomodel.TypeSlot{},
		Interval:     gomodel.TypeSlot{NotNull: duration, Nullable: gomodel.GoType{}},
		TimeOfDay:    gomodel.TypeSlot{},
		IPAddress:    gomodel.TypeSlot{},
		Map:          gomodel.TypeSlot{},
		Struct:       gomodel.TypeSlot{},
		Enum:         gomodel.TypeSlot{},
	}
}

// Emit generates every Go source file for one package targeting pgx/v5.
//
// It first refuses a request that cannot be emitted as it is, such as a nil one or one
// whose naming plan does not fit its queries, and then one Check finds an error problem
// with, for a caller that emits without checking. A slice parameter binds as one array in
// the dialect's array membership form, such as `= ANY($1)` for `IN ($1)`.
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

// preparePackage checks the request and binds its writer to the selected driver.
//
// Takes request (*emit.Request) which holds the queries and options to check.
//
// Returns emit.PreparedPackage which carries the problems and the driver-bound writer.
func (*Emitter) preparePackage(request *emit.Request) emit.PreparedPackage {
	driver := pgxDriver(request)
	return emit.PreparedPackage{
		Problems: pgxProblems(request, driver),
		Write: func(ctx context.Context) ([]gomodel.GeneratedFile, error) {
			return generate.Package(ctx, request, driver)
		},
	}
}
