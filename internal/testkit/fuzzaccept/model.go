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

package fuzzaccept

import (
	"fmt"
	"slices"
	"strings"

	"piko.sh/safeconv"

	"seagull.sh/seagull/internal/testkit/fuzzversions"
)

const (
	// version is the first byte of an acceptance input.
	version = fuzzversions.Acceptance

	// sweepFlag in the mode byte also tries every single mutation of the statement.
	sweepFlag = 1

	// headerBytes counts the version, seed and mode bytes.
	headerBytes = 3

	// mutationWidth counts the bytes of one mutation.
	mutationWidth = 3

	// maxMutations bounds the mutations one input applies.
	maxMutations = 6

	// sweepSites bounds the sites a sweep tries for each mutation and variant.
	sweepSites = 6
)

// Mutation is one grammar change, chosen by three input bytes.
type Mutation struct {
	// Operator selects the kind of change.
	Operator byte

	// Position selects the site among those the change can apply at.
	Position byte

	// Choice selects the variant of the change.
	Choice byte
}

// String names the mutation for a report.
//
// Returns string which gives the operator's name, its variant and its site.
func (m Mutation) String() string {
	return fmt.Sprintf("%s (variant %d, site %d)", m.operator().name, int(m.Choice)%m.operator().choices, m.Position)
}

// operator returns the mutation's operator.
//
// Returns operator which is the selected kind of change.
func (m Mutation) operator() operator {
	return operators[int(m.Operator)%len(operators)]
}

// apply changes a copy of the tokens.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []token which is the changed statement, or the statement unchanged when the
// mutation has nowhere to apply.
func (m Mutation) apply(tokens []token) []token {
	kind := m.operator()
	choice := int(m.Choice) % kind.choices
	sites := kind.sites(tokens, choice)
	if len(sites) == 0 {
		return tokens
	}
	site := sites[int(m.Position)%len(sites)]
	return kind.apply(slices.Clone(tokens), site, choice)
}

// Model is one decoded acceptance input.
type Model struct {
	// engine names the engine.
	engine string

	// mutations lists the changes applied to the seed, in order.
	mutations []Mutation

	// seed is the starting statement.
	seed seedStatement

	// SeedIndex selects the seed.
	SeedIndex byte

	// sweeping also tries every single mutation of the mutated statement.
	sweeping bool
}

// Candidate is one statement whose acceptance Seagull and the server must agree on.
type Candidate struct {
	// SQL is the statement.
	SQL string

	// Mutations lists the changes that made it from the seed.
	Mutations []Mutation

	// Input is the acceptance input that checks this statement alone.
	Input []byte

	// Rows reports that the seed returns rows.
	Rows bool
}

// Candidate applies some mutations to the seed.
//
// Takes mutations ([]Mutation) which are the changes, in order.
//
// Returns Candidate which holds the statement, and the input that checks it alone.
func (m Model) Candidate(mutations []Mutation) Candidate {
	return Candidate{SQL: render(m.engine, m.mutated(mutations)), Mutations: slices.Clone(mutations), Input: encode(m.SeedIndex, mutations), Rows: m.seed.rows}
}

// Candidates lists the distinct statements an input checks: the mutated seed and, for a
// sweep, every single further mutation of it.
//
// Returns []Candidate which holds each statement once.
func (m Model) Candidates() []Candidate {
	base := m.Candidate(m.mutations)
	candidates := []Candidate{base}
	if !m.sweeping {
		return candidates
	}
	seen := map[string]bool{base.SQL: true}
	for _, mutation := range sweep(m.mutated(m.mutations)) {
		candidate := m.Candidate(append(slices.Clone(m.mutations), mutation))
		if !seen[candidate.SQL] {
			seen[candidate.SQL] = true
			candidates = append(candidates, candidate)
		}
	}
	return candidates
}

// mutated applies some mutations to the seed's tokens.
//
// Takes mutations ([]Mutation) which are the changes, in order.
//
// Returns []token which is the changed statement.
func (m Model) mutated(mutations []Mutation) []token {
	tokens := m.seed.tokens
	for _, mutation := range mutations {
		tokens = mutation.apply(tokens)
	}
	return tokens
}

// Decode reads an acceptance input.
//
// Takes engine (string) which names the engine.
// Takes data ([]byte) which holds the input.
//
// Returns Model which owns its mutations.
// Returns bool which is false for another format, an unknown engine or an oversized
// input.
func Decode(engine string, data []byte) (Model, bool) {
	seeds := seedsFor(engine)
	if len(data) < headerBytes || data[0] != version || len(seeds) == 0 {
		return Model{}, false
	}
	count := (len(data) - headerBytes) / mutationWidth
	if count > maxMutations {
		return Model{}, false
	}
	mutations := make([]Mutation, 0, count)
	for index := range count {
		offset := headerBytes + index*mutationWidth
		mutations = append(mutations, Mutation{Operator: data[offset], Position: data[offset+1], Choice: data[offset+2]})
	}
	seedIndex := int(data[1]) % len(seeds)
	return Model{engine: engine, mutations: mutations, seed: seeds[seedIndex], SeedIndex: safeconv.IntToUint8(seedIndex), sweeping: data[2]&sweepFlag != 0}, true
}

// encode writes the input that checks one mutated seed alone.
//
// Takes seedIndex (byte) which selects the seed.
// Takes mutations ([]Mutation) which are the changes.
//
// Returns []byte which is the input.
func encode(seedIndex byte, mutations []Mutation) []byte {
	data := make([]byte, 0, headerBytes+mutationWidth*len(mutations))
	data = append(data, version, seedIndex, 0)
	for _, mutation := range mutations {
		data = append(data, mutation.Operator, mutation.Position, mutation.Choice)
	}
	return data
}

// Seeds returns a sweep of every seed statement.
//
// Takes engine (string) which names the engine.
//
// Returns [][]byte which holds the inputs.
func Seeds(engine string) [][]byte {
	count := len(seedsFor(engine))
	inputs := make([][]byte, 0, count)
	for index := range count {
		inputs = append(inputs, []byte{version, safeconv.IntToUint8(index), sweepFlag})
	}
	return inputs
}

// sweep lists one mutation for every operator, variant and spread of sites.
//
// Takes tokens ([]token) which is the statement.
//
// Returns []Mutation which holds the mutations.
func sweep(tokens []token) []Mutation {
	var mutations []Mutation
	for operatorIndex, kind := range operators {
		for choice := range kind.choices {
			for _, position := range spread(len(kind.sites(tokens, choice))) {
				mutations = append(mutations, Mutation{
					Operator: safeconv.IntToUint8(operatorIndex), Position: safeconv.IntToUint8(position), Choice: safeconv.IntToUint8(choice),
				})
			}
		}
	}
	return mutations
}

// spread picks up to sweepSites positions among some sites, always with the first and the
// last.
//
// Takes count (int) which is the number of sites.
//
// Returns []int which holds the chosen positions.
func spread(count int) []int {
	if count <= sweepSites {
		positions := make([]int, count)
		for index := range positions {
			positions[index] = index
		}
		return positions
	}
	positions := make([]int, 0, sweepSites)
	for index := range sweepSites - 1 {
		positions = append(positions, index*count/(sweepSites-1))
	}
	return append(positions, count-1)
}

// Describe names a candidate's mutations for a report.
//
// Takes mutations ([]Mutation) which are the changes.
//
// Returns string which lists them, or says there are none.
func Describe(mutations []Mutation) string {
	if len(mutations) == 0 {
		return "the unchanged seed"
	}
	names := make([]string, 0, len(mutations))
	for _, mutation := range mutations {
		names = append(names, mutation.String())
	}
	return strings.Join(names, ", then ")
}
