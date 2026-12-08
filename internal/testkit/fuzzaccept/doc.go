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

// Package fuzzaccept mutates valid SQL statements so that Seagull and a real server can
// be asked whether each mutant is valid.
//
// A version 22 input names a seed statement, a mode and a list of grammar mutations. The
// seeds cover INSERT, UPDATE, DELETE, SELECT with TABLE, CREATE TABLE AS and CREATE VIEW
// over four small tables. The mutations work on tokens: they drop or double a comma, drop
// or add a parenthesis, drop INTO or AS, swap the INSERT source, empty a VALUES or column
// list, add a stray word, add or remove an alias or a placeholder, and change the ON
// CONFLICT or ON DUPLICATE KEY clause. A sweep input also tries every single mutation of
// its seed, so one database serves a whole batch of statements.
//
// The package neither parses with Seagull nor talks to a server. The integration harness
// asks both and fails when they disagree.
package fuzzaccept
