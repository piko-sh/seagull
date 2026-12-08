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

// Package fuzzversions owns the first bytes of persisted model inputs. Every producer,
// decoder and reduction rule uses the same discriminants.
package fuzzversions

const (
	// Value holds the new property value.
	Value = 1

	// Grammar identifies saved grammar inputs.
	Grammar = 2

	// Migration identifies saved migration inputs.
	Migration = 4

	// IndexMigration identifies saved index migration inputs.
	IndexMigration = 6

	// IndexScope determines which existing indexes can conflict by name.
	IndexScope = 7

	// TypedScenario identifies saved typed scenario inputs.
	TypedScenario = 8

	// Relation names the affected table or view.
	Relation = 9

	// History identifies saved history inputs.
	History = 10

	// Command identifies saved command inputs.
	Command = 11

	// Runtime identifies saved runtime inputs.
	Runtime = 12

	// Execution identifies saved execution inputs.
	Execution = 13

	// QueryGrammar identifies saved query grammar inputs.
	QueryGrammar = 14

	// Typed identifies saved typed inputs.
	Typed = 15

	// Builder identifies saved builder inputs.
	Builder = 16

	// DML identifies saved DML inputs.
	DML = 17

	// Schema identifies saved schema inputs.
	Schema = 18

	// Semantic identifies saved semantic inputs.
	Semantic = 19

	// Lifecycle identifies saved lifecycle inputs.
	Lifecycle = 20

	// CLIMigrate identifies saved CLI migrate inputs.
	CLIMigrate = 21

	// Acceptance identifies saved statement acceptance inputs.
	Acceptance = 22

	// Rejection identifies saved rejection inputs.
	Rejection = 128

	// CLIWorkflow identifies saved CLI workflow inputs.
	CLIWorkflow = 129
)
