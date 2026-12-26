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
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"

	"case_runner/db"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	conn, err := sql.Open(databaseDriver, ":memory:")
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	ctx := context.Background()
	if err := applyCaseMigrations(ctx, conn); err != nil {
		return err
	}
	queries := db.New(conn)

	folders, err := queries.ListFolders(ctx)
	if err != nil {
		return err
	}
	texts, err := queries.ListFolderTexts(ctx)
	if err != nil {
		return err
	}
	notes, err := queries.ListNotes(ctx)
	if err != nil {
		return err
	}
	regions, err := queries.ListRegions(ctx)
	if err != nil {
		return err
	}
	seals, err := queries.ListSeals(ctx)
	if err != nil {
		return err
	}
	sealed := make([]map[string]any, 0, len(seals))
	for _, group := range seals {
		seal := "NULL"
		if group.Seal != nil {
			seal = hex.EncodeToString(*group.Seal)
		}
		sealed = append(sealed, map[string]any{"seal": seal, "stops": group.Stops})
	}
	found := []bool{}
	for _, id := range []int64{1, 2, 9} {
		note, err := queries.GetNote(ctx, db.GetNoteParams{ID: id, Name: "first"})
		if err != nil {
			return err
		}
		found = append(found, note.Notes != nil)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"folders": folders, "texts": texts, "notes": notes, "found": found, "regions": regions, "seals": sealed})
}
