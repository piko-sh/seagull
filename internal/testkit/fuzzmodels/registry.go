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

// Package fuzzmodels connects saved formats to their seed producers and decoders. The
// database, CLI and compiler oracles stay with their callers.
package fuzzmodels

import (
	"slices"
	"testing"

	"seagull.sh/seagull/internal/testkit/fuzzaccept"
	"seagull.sh/seagull/internal/testkit/fuzzbuilder"
	"seagull.sh/seagull/internal/testkit/fuzzcase"
	"seagull.sh/seagull/internal/testkit/fuzzcli"
	"seagull.sh/seagull/internal/testkit/fuzzschema"
	"seagull.sh/seagull/internal/testkit/fuzzsemantic"
	"seagull.sh/seagull/internal/testkit/fuzztyped"
	"seagull.sh/seagull/internal/testkit/fuzzversions"
)

// Format identifies an existing persisted corpus and its first byte.
type Format struct {
	// Name identifies the saved input format.
	Name string

	// Version identifies the format in the first input byte.
	Version byte
}

// Model couples a typed decoder to the seeds and byte formats it accepts.
type Model[M any] struct {
	// decode reads an engine's input and reports whether the model accepts it.
	decode func(string, []byte) (M, bool)

	// seeds returns the model's seed corpus for an engine.
	seeds func(string) [][]byte

	// skip gives the reason to skip an unsupported input.
	skip string

	// formats lists the input formats the decoder accepts.
	formats []Format
}

// register preserves a decoder's accepted formats in persisted order.
//
// Takes seeds (func(string) [][]byte) which supplies the seed corpus.
// Takes decode (func(string, []byte) (M, bool)) which reads one encoded input for an
// engine.
// Takes skip (string) which gives the reason to skip an unsupported input.
// Takes formats (...Format) which lists the accepted format bytes.
//
// Returns Model[M] which pairs the decoder with its seed corpus and formats.
func register[M any](seeds func(string) [][]byte, decode func(string, []byte) (M, bool), skip string, formats ...Format) Model[M] {
	return Model[M]{seeds: seeds, decode: decode, skip: skip, formats: formats}
}

// independent adapts a corpus whose inputs apply to all supported engines.
//
// Takes seeds (func() [][]byte) which supplies the seed corpus.
//
// Returns func(string) [][]byte which returns the same corpus for every engine.
func independent(seeds func() [][]byte) func(string) [][]byte {
	return func(string) [][]byte { return seeds() }
}

// Formats returns the saved formats this decoder owns.
//
// Returns []Format which holds a copy of the format list.
func (m Model[M]) Formats() []Format { return slices.Clone(m.formats) }

// Seeds returns the existing seed corpus for an engine.
//
// Takes engine (string) which selects the database dialect.
//
// Returns [][]byte which holds the encoded seed inputs for the engine.
func (m Model[M]) Seeds(engine string) [][]byte { return m.seeds(engine) }

// WithSeeds selects a different corpus for the same decoder, including execution modes.
//
// Takes seeds (func(string) [][]byte) which supplies the seed corpus.
//
// Returns Model[M] which uses the supplied corpus and retains the decoder.
func (m Model[M]) WithSeeds(seeds func(string) [][]byte) Model[M] {
	m.seeds = seeds
	return m
}

// Decode calls the registered decoder for its declared envelope.
//
// Takes engine (string) which selects the database dialect.
// Takes data ([]byte) which holds the encoded input.
//
// Returns M which holds the decoded input, or its zero value for an unrecognised format.
// Returns bool which reports whether the decoder accepted the input.
func (m Model[M]) Decode(engine string, data []byte) (M, bool) {
	if len(data) != 0 {
		for _, format := range m.formats {
			if data[0] == format.Version {
				return m.decode(engine, data)
			}
		}
	}
	var zero M
	return zero, false
}

// Accepts reports whether the decoder accepts this input on an engine.
//
// Takes engine (string) which selects the database dialect.
// Takes data ([]byte) which holds the encoded input.
//
// Returns bool which reports whether the model can decode the input.
func (m Model[M]) Accepts(engine string, data []byte) bool {
	_, ok := m.Decode(engine, data)
	return ok
}

// RunFuzz supplies one decoded input and its original bytes to an independent oracle.
//
// Takes f (*testing.F) which registers the seeds and fuzz target.
// Takes engine (string) which selects the database dialect.
// Takes model (Model[M]) which supplies the seeds and decoder.
// Takes check (func(*testing.T, []byte, M)) which verifies each accepted input.
func RunFuzz[M any](f *testing.F, engine string, model Model[M], check func(*testing.T, []byte, M)) {
	f.Helper()
	for _, seed := range model.Seeds(engine) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		input, ok := model.Decode(engine, data)
		if !ok {
			t.Skip(model.skip)
		}
		check(t, data, input)
	})
}

// Descriptor is the common inspection surface across the different typed decoders.
type Descriptor interface {
	// Formats lists the formats accepted by the decoder.
	//
	// Returns []Format which holds a copy of the format list.
	Formats() []Format

	// Seeds returns the seed inputs for an engine.
	//
	// Takes engine (string) which selects the database dialect.
	//
	// Returns [][]byte which holds the encoded seed inputs for the engine.
	Seeds(engine string) [][]byte

	// Accepts reports whether the decoder accepts an input.
	//
	// Takes engine (string) which selects the database dialect.
	// Takes data ([]byte) which holds the encoded input.
	//
	// Returns bool which reports whether the model can decode the input.
	Accepts(engine string, data []byte) bool
}

var (
	// Query describes value and expression grammar queries.
	Query = register(fuzzcase.Seeds, fuzzcase.Decode, "unsupported version, shape or size",
		Format{Name: "fuzzcase.value", Version: fuzzversions.Value},
		Format{Name: "fuzzcase.grammar", Version: fuzzversions.Grammar})

	// Migration describes schema and index operations.
	Migration = register(fuzzcase.MigrationSeeds, fuzzcase.DecodeMigration, "unsupported migration envelope",
		Format{Name: "fuzzcase.migration", Version: fuzzversions.Migration},
		Format{Name: "fuzzcase.indexMigration", Version: fuzzversions.IndexMigration},
		Format{Name: "fuzzcase.indexScope", Version: fuzzversions.IndexScope})

	// Scenario describes typed queries, relations and query grammar.
	Scenario = register(fuzzcase.ScenarioSeeds, fuzzcase.DecodeScenario, "unsupported scenario envelope",
		Format{Name: "fuzzcase.typed", Version: fuzzversions.TypedScenario},
		Format{Name: "fuzzcase.relation", Version: fuzzversions.Relation},
		Format{Name: "fuzzcase.queryGrammar", Version: fuzzversions.QueryGrammar})

	// History describes equivalent schema histories.
	History = register(fuzzcase.HistorySeeds, fuzzcase.DecodeHistory, "unsupported history envelope",
		Format{Name: "fuzzcase.history", Version: fuzzversions.History})

	// Commands describes data mutation sequences.
	Commands = register(fuzzcase.CommandSeeds, fuzzcase.DecodeCommands, "unsupported command envelope",
		Format{Name: "fuzzcase.command", Version: fuzzversions.Command})

	// Runtime describes generated native operations.
	Runtime = register(fuzzcase.RuntimeSeeds, fuzzcase.DecodeRuntime, "unsupported native runtime envelope",
		Format{Name: "fuzzcase.runtime", Version: fuzzversions.Runtime})

	// Execution describes migration execution sequences.
	Execution = register(independent(fuzzcase.ExecutionSeeds), fuzzcase.DecodeExecution, "unsupported migration execution envelope",
		Format{Name: "fuzzcase.execution", Version: fuzzversions.Execution})

	// Typed describes typed values and expression observations.
	Typed = register(fuzztyped.Seeds, fuzztyped.Decode, "unsupported typed value envelope",
		Format{Name: "fuzztyped", Version: fuzzversions.Typed})

	// Builder describes runtime builder call sequences.
	Builder = register(fuzzbuilder.Seeds, fuzzbuilder.Decode, "unsupported runtime builder envelope",
		Format{Name: "fuzzbuilder", Version: fuzzversions.Builder})

	// DML describes modelled data changes across execution modes.
	DML = register(fuzzcase.DMLSeeds, fuzzcase.DecodeDML, "unsupported version 17 envelope",
		Format{Name: "fuzzcase.dml", Version: fuzzversions.DML})

	// Schema describes native schema histories.
	Schema = register(fuzzschema.Seeds, fuzzschema.Decode, "unsupported schema history envelope",
		Format{Name: "fuzzschema", Version: fuzzversions.Schema})

	// Semantic describes independent relations between query results.
	Semantic = register(fuzzsemantic.Seeds, fuzzsemantic.Decode, "unsupported semantic relation envelope",
		Format{Name: "fuzzsemantic", Version: fuzzversions.Semantic})

	// Lifecycle describes migration lifecycle operations.
	Lifecycle = register(independent(fuzzcase.LifecycleSeeds), fuzzcase.DecodeLifecycle, "unsupported migration lifecycle envelope",
		Format{Name: "fuzzcase.lifecycle", Version: fuzzversions.Lifecycle})

	// CLIMigrate describes the migration command workflow.
	CLIMigrate = register(independent(fuzzcli.MigrateSeeds), fuzzcli.DecodeMigrate, "unsupported migrate workflow envelope",
		Format{Name: "fuzzcli.migrate", Version: fuzzversions.CLIMigrate})

	// Rejection describes expected SQL rejections.
	Rejection = register(independent(fuzzcase.RejectionSeeds), fuzzcase.DecodeRejection, "unsupported rejection envelope",
		Format{Name: "fuzzcase.rejection", Version: fuzzversions.Rejection})

	// Acceptance describes mutated statements whose validity Seagull and the server must
	// agree on.
	Acceptance = register(fuzzaccept.Seeds, fuzzaccept.Decode, "unsupported acceptance envelope",
		Format{Name: "fuzzaccept", Version: fuzzversions.Acceptance})

	// CLIWorkflow describes command-line generation workflows.
	CLIWorkflow = register(fuzzcli.WorkflowSeeds, fuzzcli.DecodeWorkflow, "unsupported CLI workflow envelope",
		Format{Name: "fuzzcase.invalid", Version: fuzzversions.CLIWorkflow})
)

// All returns every decoder used by a versioned test corpus.
//
// Returns []Descriptor which lists the registered model descriptors.
func All() []Descriptor {
	return []Descriptor{
		Query, Migration, Scenario, History, Commands, Runtime, Execution, Typed,
		Builder, DML, Schema, Semantic, Lifecycle, CLIMigrate, Rejection, CLIWorkflow, Acceptance,
	}
}
