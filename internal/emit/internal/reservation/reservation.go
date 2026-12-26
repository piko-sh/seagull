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

// Package reservation builds the names each built-in emitter reserves from the naming
// plan. These are the default reservation's package-level names, imports, methods and
// files, which cover every built-in emitter, with only the locals the emitter's own
// generated bodies declare, so a query's parameters keep their names wherever the emitter
// allows.
package reservation

import (
	"slices"

	"seagull.sh/seagull/internal/dialect"
	"seagull.sh/seagull/internal/emit"
	"seagull.sh/seagull/internal/emit/emitkit"
	"seagull.sh/seagull/internal/gogen/goast"
)

var (
	// sharedLocals lists local names reserved by the shared method builders.
	//
	// The naming plan avoids these where a local could shadow a planned declaration or
	// argument. Reservation tests check the list against generated code.
	sharedLocals = []string{
		"args", "builder", "ctx", "entry", "err", "exists", "groupIndex", "groupKey",
		"query", "results", "row", "rows", "yield",
	}

	// EnumLocals lists the locals the shared method builders declare for a driver that scans
	// an enum type the package declares through Go's own strings. They hold the raw values a
	// row is scanned into before they are converted.
	EnumLocals = []string{goast.IdentRaw}
)

// For returns the reservation of a built-in emitter. It is the default reservation, whose
// package-level names, imports, methods and files cover every built-in emitter, with the
// locals of the shared method builders and the emitter's own.
//
// Takes info (*dialect.Facts) which describes the dialect. For does not change it.
// Takes style (*emit.Style) which holds the helper and error prefixes. For does not
// change it.
// Takes locals ([]string) which are the locals the emitter's own builders declare.
//
// Returns emit.Reservation which holds the names, each listed once.
func For(info *dialect.Facts, style *emit.Style, locals []string) emit.Reservation {
	reservation := emitkit.DefaultReservation(info, style)
	reservation.Locals = unique(sharedLocals, locals)
	return reservation
}

// unique returns the names of lists, each once, sorted.
//
// Takes lists (...[]string) which hold the names.
//
// Returns []string which holds them.
func unique(lists ...[]string) []string {
	names := slices.Concat(lists...)
	slices.Sort(names)
	return slices.Compact(names)
}
