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

package fuzztyped

import (
	"encoding/binary"
	"math"
	"slices"

	"seagull.sh/seagull/internal/testkit/engineprofile"
)

const (
	// expressionSeeds is the number of expression seeds per mode.
	expressionSeeds = 9

	// updateStride separates a seed's update choice from its first row.
	updateStride = 3
)

// Seeds returns inputs that write every boundary value of every admitted family, filter
// by each and run every expression query, in every emitter mode.
//
// Takes engine (string) which names the dialect.
//
// Returns [][]byte which holds the seeds.
func Seeds(engine string) [][]byte {
	if !Supported(engine) {
		return nil
	}
	var seeds [][]byte
	usable := admitted(engine)
	for _, mode := range []Mode{ModeDatabaseSQL, ModePrepared, ModeNative} {
		if !ModeSupported(engine, mode) {
			continue
		}
		for index, entry := range usable {
			seeds = append(seeds, familySeeds(engine, mode, index, entry)...)
		}
		seeds = append(seeds, collationSeed(engine, mode, len(usable)))
		for offset := range expressionSeeds {
			seed := []byte{Version, byte(mode), seedByte(len(usable)), maxRows - 1}
			for choice := range maxRows*expressionRowWidth + len(expressions)*expressionRowWidth {
				seed = append(seed, seedByte(choice*(offset+1)+offset))
			}
			seeds = append(seeds, seed)
		}
	}
	return seeds
}

// collationSeed puts an empty string, abc, AbC and another abc in the same table and
// binds abc in both directions. The matching rows distinguish binary and NOCASE equality
// and the repeated word exercises the secondary sort key.
//
// Takes engine (string) which selects admitted methods.
// Takes mode (Mode) which selects the generated emitter.
// Takes family (int) which selects the expression case.
//
// Returns []byte which reaches the sort and binding witnesses together.
func collationSeed(engine string, mode Mode, family int) []byte {
	rows := []string{"abc", "", "AbC", "abc"}
	data := []byte{Version, byte(mode), seedByte(family), seedByte(len(rows) - 1)}
	for _, value := range rows {
		data = append(data, 0, 0, seedByte(slices.Index(textRows, value)))
	}
	for _, entry := range admittedExpressions(engine) {
		value := byte(0)
		if entry.name == exprCollatedColumnLeft || entry.name == exprCollatedColumnRight {
			value = seedByte(slices.Index(textValues, "abc"))
		}
		for range entry.params {
			data = append(data, value)
		}
	}
	return data
}

// familySeeds writes each of a family's values first in turn and filters by it.
//
// Takes engine (string) which determines whether binary32 words are supported.
// Takes mode (Mode) which selects the emitter.
// Takes index (int) which is the family's position among the admitted families.
// Takes entry (*family) which is the family.
//
// Returns [][]byte which holds one seed per boundary value.
func familySeeds(engine string, mode Mode, index int, entry *family) [][]byte {
	seeds := make([][]byte, 0, len(entry.values))
	for start := range entry.values {
		seed := make([]byte, 0, choiceStart+maxRows+updateStride)
		seed = append(seed, Version, byte(mode), seedByte(index), maxRows-1)
		for row := range maxRows {
			seed = append(seed, seedByte(start+row))
		}
		seeds = append(seeds, append(seed, seedByte(2*start+1), seedByte(start), seedByte(start+updateStride)))
	}
	if float32WordQuery(engine) != "" && entry.name == "Float" {
		const (
			firstSignallingNaN = 0x7f800001
			positivePayload    = 0x7fa12345
			negativePayload    = 0xff800123
		)
		for _, word := range []uint32{firstSignallingNaN, positivePayload, negativePayload} {
			seed := []byte{Version, byte(mode), seedByte(index), 0, 0, 0}
			if engine != engineprofile.ClickHouse {
				seed = append(seed, 0, 0)
			}
			seeds = append(seeds, binary.BigEndian.AppendUint32(seed, word))
		}
	}
	return seeds
}

// seedByte keeps the low byte of a small seed choice.
//
// Takes choice (int) which is a nonnegative choice.
//
// Returns byte which holds its low eight bits.
func seedByte(choice int) byte {
	return byte(choice & math.MaxUint8)
}
