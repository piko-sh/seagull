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
	"fmt"
	"os"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"

	"case_runner/db"
)

const seed = `INSERT INTO readings (id, taken_at, local_at, taken_on, span, ident, amount, label, total, document) VALUES
    (1, '2024-03-05 10:11:12.5+00', '2024-03-05 10:11:12.5', '2024-03-05', '1 day 01:30:00', 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', -12.050, 'gull', 9007199254740993, '{"note": "calm"}'),
    (2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL)`

func render(value reflect.Value) string {
	if value.Kind() == reflect.Struct && value.NumField() == 2 && value.Type().Field(0).Name == "V" && value.Type().Field(1).Name == "Valid" {
		if !value.Field(1).Bool() {
			return "NULL"
		}
		value = value.Field(0)
	}
	switch typed := value.Interface().(type) {
	case time.Time:
		return typed.UTC().Format(time.RFC3339Nano)
	default:
		return fmt.Sprintf("%v", typed)
	}
}

func read(ctx context.Context, queries *db.Queries, id int32) map[string]string {
	row, err := queries.ReadReading(ctx, id)
	if err != nil {
		return map[string]string{"error": err.Error()}
	}
	fields := map[string]string{}
	value := reflect.ValueOf(row)
	for index := range value.NumField() {
		fields[value.Type().Field(index).Name] = render(value.Field(index))
	}
	return fields
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL")+"&search_path="+os.Getenv("DATABASE_SCHEMA"))
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, seed); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	simple, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL")+"&default_query_exec_mode=simple_protocol&search_path="+os.Getenv("DATABASE_SCHEMA"))
	if err != nil {
		return err
	}
	defer simple.Close(ctx)

	results := map[string]map[string]string{}
	for _, protocol := range []struct {
		conn *pgx.Conn
		name string
	}{{conn: conn, name: "binary"}, {conn: simple, name: "simple"}} {
		queries := db.New(protocol.conn)
		results[protocol.name+" values"] = read(ctx, queries, 1)
		results[protocol.name+" nulls"] = read(ctx, queries, 2)
	}
	return json.NewEncoder(os.Stdout).Encode(results)
}
