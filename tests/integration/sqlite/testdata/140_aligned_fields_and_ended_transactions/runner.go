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
	"reflect"
	"strings"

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
	if err := queries.AddFile(ctx, db.AddFileParams{Ready: true, ID: 1, Done: false, Name: "kept", Content: []byte{1}}); err != nil {
		return err
	}

	lost := db.AddFileParams{Ready: true, ID: 2, Done: true, Name: "lost", Content: nil}
	panicked := panics(func() {
		_ = queries.RunInTx(ctx, conn, func(inside *db.Queries) error {
			if err := inside.AddFile(ctx, lost); err != nil {
				return err
			}
			panic("stop")
		})
	})
	conflict := queries.RunInTx(ctx, conn, func(inside *db.Queries) error {
		return inside.AddFile(ctx, db.AddFileParams{Ready: true, ID: 3, Done: true, Name: "kept", Content: nil})
	})
	joined := conflict != nil && strings.Contains(conflict.Error(), "UNIQUE") && strings.Contains(conflict.Error(), "no transaction is active")

	failure := errors.New("stop")
	ended, cancel := context.WithCancel(ctx)
	stopped := queries.RunInTx(ended, conn, func(*db.Queries) error {
		cancel()
		return failure
	})

	files := []string{}
	rows, err := queries.ListFiles(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		files = append(files, fmt.Sprintf("%t %d %t %s %x", row.Ready, row.ID, row.Done, row.Name, row.Content))
	}
	order := []string{}
	for field := range reflect.TypeFor[db.ListFilesRow]().Fields() {
		order = append(order, field.Name)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"files": files, "order": order, "panicked": panicked, "failure joined": joined,
		"only the failure": stopped == failure, "nil transaction panics": panics(func() { queries.WithTx(nil) })})
}
