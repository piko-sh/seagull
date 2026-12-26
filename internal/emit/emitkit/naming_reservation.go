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

package emitkit

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/gogen/goast"
)

const (
	// defaultReceiver is the receiver of every built-in emitter's Queries methods.
	defaultReceiver = "queries"

	// sentinelPrefix starts the name of an unexported generated sentinel error, before the
	// helper prefix in Go casing.
	sentinelPrefix = "err"

	// errorValuePrefix starts the name of an exported generated error value, before the
	// error prefix in Go casing.
	errorValuePrefix = "Err"

	// inlineJSONFileSuffix ends the name of the file declaring the inline JSON type, after
	// the helper prefix.
	inlineJSONFileSuffix = "_json.go"

	// inlineNullFileSuffix ends the name of the file declaring the generated Null type,
	// after the helper prefix.
	inlineNullFileSuffix = "_null.go"

	// jsonCodecFileSuffix ends the name of the file declaring the JSON codec setting, after
	// the helper prefix.
	jsonCodecFileSuffix = "_json_codec.go"

	// NullPgxFileSuffix ends the name of the file holding the pgx scanner methods of the
	// generated Null type, after the helper prefix.
	NullPgxFileSuffix = "_null_pgx.go"
)

var (
	// defaultLocals lists names reserved for the built-in emitters' generated locals.
	//
	// The naming plan avoids these where generated variables could shadow query declarations
	// or arguments. Reservation tests check the list against generated code.
	defaultLocals = []string{
		"args", "batch", "builder", "bulkRow", "bulkRows", "chunk", "ctx", "db", "end", "entry", "err", "exists",
		"groupIndex", "groupKey", "i", "item", "offset", "owns",
		"query", "raw", "results", "row", "rows", "scanned", "values", "yield",
	}

	// queryDeclarations are generated directly by the connection builders.
	queryDeclarations = []string{"DBTX", "New", "NewWithReplica", "Queries", "dbtxWrapper"}

	// defaultMethods lists the methods and fields the built-in emitters declare on Queries.
	defaultMethods = []string{"RunInTx", "WithTx", "db", "reader", "wrapDBTX", "wrapper", "writer"}

	// prefixedFileSuffixes lists the ends of the file names the built-in emitters write
	// after the helper prefix.
	prefixedFileSuffixes = []string{inlineJSONFileSuffix, inlineNullFileSuffix, NullPgxFileSuffix, jsonCodecFileSuffix}
)

// importList holds import paths in the order their qualifiers are claimed.
type importList []string

// AddImport appends import paths to the list.
//
// Takes paths (...string) which are the import paths, in order.
func (list *importList) AddImport(paths ...string) {
	*list = append(*list, paths...)
}

// DefaultReservation returns the reservation of an emitter that does not implement
// emit.ReserverPort. It holds every name any built-in emitter's generated code uses where
// a planned name could meet it, so a plan made with it is safe for any of them.
//
// It reserves more than one emitter needs, so an emitter that knows its own names should
// implement emit.ReserverPort.
//
// Takes style (*emit.Style) which holds the helper and error prefixes the helper names
// start with. DefaultReservation does not change it.
//
// Returns emit.Reservation which holds the names.
func DefaultReservation(_ *dialect.Facts, style *emit.Style) emit.Reservation {
	declarations := slices.Clone(queryDeclarations)
	for _, canonical := range helperDeclarations() {
		switch {
		case canonical == emit.InlineJSONTypeName || canonical == emit.InlineNullTypeName ||
			canonical == emit.InlineNullOfName || canonical == emit.InlineNullFromName || canonical == "QueryName":
			continue
		case strings.HasPrefix(canonical, "ErrSgl"):
			declarations = append(declarations, errorValuePrefix+goast.SnakeToPascalCase(style.ErrorPrefix)+strings.TrimPrefix(canonical, "ErrSgl"))
		case strings.HasPrefix(canonical, "errSgl"):
			declarations = append(declarations, sentinelName(style.HelperPrefix, strings.TrimPrefix(canonical, "errSgl")))
		case style.HelperPrefix != "sgl" && strings.HasPrefix(canonical, "sgl"):
			declarations = append(declarations, style.HelperPrefix+strings.TrimPrefix(canonical, "sgl"))
		default:
			declarations = append(declarations, canonical)
		}
	}
	slices.Sort(declarations)
	declarations = slices.Compact(declarations)
	files := slices.Clone(fixedHelperFiles())
	for _, suffix := range prefixedFileSuffixes {
		files = append(files, style.HelperPrefix+suffix)
	}
	slices.Sort(files)
	return emit.Reservation{
		Receiver:     defaultReceiver,
		Locals:       slices.Clone(defaultLocals),
		Imports:      defaultImports(style),
		Declarations: declarations,
		Methods:      slices.Clone(defaultMethods),
		Files:        files,
	}
}

// ReservationFor returns the names an emitter reserves, those its emit.ReserverPort gives
// or DefaultReservation's when it does not implement one.
//
// Takes emitter (emit.EmitterPort) which is the emitter.
// Takes info (*dialect.Facts) which describes the dialect. ReservationFor does not change
// it.
// Takes style (*emit.Style) which holds the style of the generated code. ReservationFor
// does not change it.
//
// Returns emit.Reservation which holds the names.
func ReservationFor(emitter emit.EmitterPort, info *dialect.Facts, style *emit.Style) emit.Reservation {
	if reserver := emit.CapabilitiesOf(emitter).Reserver; reserver != nil {
		return reserver.Reserve(info, style)
	}
	return DefaultReservation(info, style)
}

// defaultImports returns the import paths the built-in emitters' generated files use, the
// standard library first.
//
// Of the two driver packages, database/sql/driver comes first and keeps the qualifier
// driver. A style writing current idioms adds iter, whose Seq2 a stream method returns.
//
// Takes style (*emit.Style) which says whether the code is written in current idioms.
//
// Returns []string which holds the import paths in order.
func defaultImports(style *emit.Style) []string {
	var imports importList
	imports.AddImport("cmp", "context", "database/sql", "database/sql/driver", "encoding/json", "errors", "fmt",
		"math/big", "net", "net/netip", "reflect", "regexp", "slices", "strconv", "strings", "sync", "time")
	imports.AddImport("github.com/ClickHouse/clickhouse-go/v2", "github.com/ClickHouse/clickhouse-go/v2/lib/chcol",
		"github.com/ClickHouse/clickhouse-go/v2/lib/driver",
		"github.com/cockroachdb/apd/v3", "github.com/duckdb/duckdb-go/v2", "github.com/go-sql-driver/mysql",
		"github.com/jackc/pgx/v5", "github.com/jackc/pgx/v5/pgconn", "github.com/lib/pq",
		"github.com/shopspring/decimal")
	if style.ModernIdioms {
		imports.AddImport("iter")
	}
	return imports
}

// sentinelName returns the name of an unexported generated sentinel error, made of err,
// the helper prefix with its first letter upper-cased, and the suffix.
//
// Takes helperPrefix (string) which is the style's helper prefix.
// Takes suffix (string) which ends the name.
//
// Returns string which is the sentinel's name.
func sentinelName(helperPrefix, suffix string) string {
	first, width := utf8.DecodeRuneInString(helperPrefix)
	if width == 0 {
		return sentinelPrefix + suffix
	}
	return sentinelPrefix + string(unicode.ToUpper(first)) + helperPrefix[width:] + suffix
}
