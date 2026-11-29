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
	"case_runner/db"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	connection, err := sql.Open(databaseDriver, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer connection.Close()
	connection.SetMaxOpenConns(1)
	ctx := context.Background()
	if err := applyCaseMigrations(ctx, connection); err != nil {
		return err
	}
	queries := db.New(connection)
	if err := checkBinary32(ctx, connection, queries); err != nil {
		return err
	}
	values := []float64{math.SmallestNonzeroFloat64, -math.SmallestNonzeroFloat64, float64(math.SmallestNonzeroFloat32), -float64(math.SmallestNonzeroFloat32), 1, math.MaxFloat64, 0}
	for _, value := range values {
		if err := queries.AddFloat(ctx, value); err != nil {
			return fmt.Errorf("insert %g: %w", value, err)
		}
	}
	for _, value := range values {
		rows, err := queries.ReadFloat(value).All(ctx)
		if err != nil || len(rows) != 1 || math.Float64bits(rows[0].Value) != math.Float64bits(value) {
			return fmt.Errorf("round trip %g: %v, %v", value, rows, err)
		}
		count, err := queries.ReadFloat(value).Count(ctx)
		if err != nil || count != 1 {
			return fmt.Errorf("count %g: %d, %v", value, count, err)
		}
		count, err = queries.ReadArithmetic(value).Count(ctx)
		if err != nil || count != 1 {
			return fmt.Errorf("arithmetic %g: %d, %v", value, count, err)
		}
		selected, err := queries.ReadSlice(ctx, db.ReadSliceParams{Value: []float64{value}})
		count = int64(len(selected))
		if err != nil || count != 1 {
			return fmt.Errorf("slice %g: %d, %v", value, count, err)
		}
		for _, operator := range []string{"=", "IN"} {
			var bound any = value
			if operator == "IN" {
				bound = []float64{value}
			}
			count, err = queries.BrowseFloats().Where("value", operator, bound).Count(ctx)
			if err != nil || count != 1 {
				return fmt.Errorf("filter %s %g: %d, %v", operator, value, count, err)
			}
		}
	}
	selected, err := queries.ReadSlice(ctx, db.ReadSliceParams{Value: []float64{math.SmallestNonzeroFloat64, 1}})
	if err != nil || len(selected) != 2 {
		return fmt.Errorf("multiple list values: %v, %v", selected, err)
	}
	minimum32 := float32(math.SmallestNonzeroFloat32)
	count, err := queries.BrowseFloats().Where("value", "=", &minimum32).Count(ctx)
	if err != nil || count != 1 {
		return fmt.Errorf("float32 pointer: %d, %v", count, err)
	}
	minimum := math.SmallestNonzeroFloat64
	for _, value := range []*float64{nil, &minimum} {
		if err := queries.AddNullable(ctx, db.NullFrom(value)); err != nil {
			return err
		}
	}
	count, err = queries.ReadNullable(db.NullOf(minimum)).Count(ctx)
	if err != nil || count != 1 {
		return fmt.Errorf("nullable: %d, %v", count, err)
	}
	count, err = queries.ReadNullable(db.Null[float64]{}).Count(ctx)
	if err != nil || count != 0 {
		return fmt.Errorf("NULL: %d, %v", count, err)
	}
	return json.NewEncoder(os.Stdout).Encode("ok")
}

func checkBinary32(ctx context.Context, connection *sql.DB, queries *db.Queries) error {
	words := []uint32{0, 1, 0x80000000, 0x3f800000, 0x7f800001, 0x7fa12345, 0xff800123, 0x7fc00123, 0x7f800000, 0xff800000}
	var batch []db.CopyBinary32Params
	for i, word := range words {
		value := math.Float32frombits(word)
		optional := db.NullOf(value)
		if i == 0 {
			optional = db.Null[float32]{}
		}
		if err := queries.AddBinary32(ctx, db.AddBinary32Params{ID: int32(i), Value: value, Optional: optional}); err != nil {
			return err
		}
		batch = append(batch, db.CopyBinary32Params{ID: int32(len(words) + i), Value: value, Optional: optional})
	}
	if err := queries.CopyBinary32(ctx, batch); err != nil {
		return err
	}
	for i := range batch {
		batch[i].ID += int32(len(words))
	}
	tx, err := connection.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := queries.WithTx(tx).CopyBinary32(ctx, batch); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for offset := range 3 {
		for i, word := range words {
			rows, err := queries.ReadBinary32(ctx, int32(offset*len(words)+i))
			if err != nil {
				return err
			}
			if len(rows) != 1 {
				return fmt.Errorf("binary32 %08x returned %d rows", word, len(rows))
			}
			row := rows[0]
			if got := math.Float32bits(row.Value); got != word {
				return fmt.Errorf("binary32 method %d stored %08x for %08x", offset, got, word)
			}
			if row.Optional.Valid != (i != 0) || row.Optional.Valid && math.Float32bits(row.Optional.V) != word {
				return fmt.Errorf("binary32 method %d nullable value for %08x: %+v", offset, word, row.Optional)
			}
		}
	}
	return nil
}
