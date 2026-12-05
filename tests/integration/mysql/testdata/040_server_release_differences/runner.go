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

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	_ "github.com/go-sql-driver/mysql"

	"case_runner/db"
)

const seed = `INSERT INTO harbours (id, name) VALUES (1, 'Padstow')`

type results map[string]any

func (r results) record(name string, read func() (any, error)) {
	value, err := read()
	if err != nil {
		r[name] = "error: " + err.Error()
		return
	}
	r[name] = value
}

func main() {
	conn, err := sql.Open("mysql", os.Getenv("DATABASE_URL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)

	ctx := context.Background()
	if _, err := conn.ExecContext(ctx, seed); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	queries := db.New(conn)
	output := results{}
	output.record("moored_boat", func() (any, error) {
		return "added", queries.AddBoat(ctx, db.AddBoatParams{ID: 1, Name: "Gull", HarbourID: db.NullOf(int32(1)), HomeID: db.NullOf(int32(1))})
	})
	output.record("unknown_harbour_refused", func() (any, error) {
		err := queries.AddBoat(ctx, db.AddBoatParams{ID: 2, Name: "Tern", HarbourID: db.NullOf(int32(99)), HomeID: db.Null[int32]{}})
		return err != nil, nil
	})
	output.record("unknown_home_refused", func() (any, error) {
		err := queries.AddBoat(ctx, db.AddBoatParams{ID: 3, Name: "Puffin", HarbourID: db.Null[int32]{}, HomeID: db.NullOf(int32(98))})
		return err != nil, nil
	})
	output.record("boats", func() (any, error) { return queries.ListBoats(ctx) })
	output.record("empty_catch_rollup", func() (any, error) { return queries.CatchRollup(ctx) })

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
