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
	"errors"
	"fmt"
	"os"

	_ "github.com/go-sql-driver/mysql"

	"case_runner/db"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	conn, err := sql.Open("mysql", os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer conn.Close()
	queries := db.New(conn)

	if err := queries.AddFiles(ctx, []db.AddFilesParams{{ID: 1, Name: "a", Content: []byte{1}}, {ID: 2, Name: "b", Content: []byte{2, 3}}}); err != nil {
		return fmt.Errorf("AddFiles: %w", err)
	}
	saved := []db.SaveFilesParams{{ID: 1, Name: "c", Content: []byte{4}}, {ID: 3, Name: "d", Content: []byte{5}}, {ID: 1, Name: "e", Content: []byte{6}}}
	if err := queries.SaveFiles(ctx, saved); err != nil {
		return fmt.Errorf("SaveFiles: %w", err)
	}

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

	failure := errors.New("stop")
	ended, cancel := context.WithCancel(ctx)
	stopped := queries.RunInTx(ended, conn, func(*db.Queries) error {
		cancel()
		return failure
	})
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"files": files, "only the failure": stopped == failure})
}
