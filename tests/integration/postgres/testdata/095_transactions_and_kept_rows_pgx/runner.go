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
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"case_runner/db"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func panics(call func()) (panicked bool) {
	defer func() { panicked = recover() != nil }()
	call()
	return false
}

func run() error {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL")+"&search_path="+os.Getenv("DATABASE_SCHEMA"))
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	queries := db.New(conn)
	if err := queries.RunInTx(ctx, conn, func(inside *db.Queries) error {
		return errors.Join(inside.AddFile(ctx, db.AddFileParams{ID: 1, Name: "kept", Content: []byte{1}}),
			inside.AddFile(ctx, db.AddFileParams{ID: 2, Name: "kept", Content: []byte{2, 3}}))
	}); err != nil {
		return err
	}

	lost := db.AddFileParams{ID: 3, Name: "lost", Content: nil}
	failure := errors.New("stop")
	ended, cancel := context.WithCancel(ctx)
	stopped := queries.RunInTx(ended, conn, func(inside *db.Queries) error {
		if err := inside.AddFile(ctx, lost); err != nil {
			return err
		}
		cancel()
		return failure
	})
	panicked := panics(func() {
		_ = queries.RunInTx(ctx, conn, func(inside *db.Queries) error {
			if err := inside.AddFile(ctx, lost); err != nil {
				return err
			}
			panic("stop")
		})
	})

	var kept []db.StreamFilesRow
	for row, err := range queries.StreamFiles(ctx) {
		if err != nil {
			return fmt.Errorf("StreamFiles: %w", err)
		}
		kept = append(kept, row)
	}
	files := []string{}
	for _, row := range kept {
		files = append(files, fmt.Sprintf("%d %s %x", row.ID, row.Name, row.Content))
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"files": files, "only the failure": stopped == failure, "panicked": panicked,
		"nil transaction panics": panics(func() { queries.WithTx(nil) })})
}
