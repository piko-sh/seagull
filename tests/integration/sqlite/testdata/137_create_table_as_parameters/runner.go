package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	"case_runner/db"
)

type copiedItem struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

func main() {
	conn, err := sql.Open(databaseDriver, ":memory:")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)

	ctx := context.Background()
	for _, statement := range append(caseMigrations,
		`INSERT INTO items (id, label, price) VALUES (1, 'pen', 2), (2, 'book', 12), (3, 'lamp', 40)`,
	) {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	queries := db.New(conn)
	if err := queries.CopyItemsInRange(ctx, db.CopyItemsInRangeParams{MinPrice: 10, MaxPrice: 50}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	rows, err := conn.QueryContext(ctx, `SELECT id, label FROM items_in_range ORDER BY id`)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer rows.Close()
	copied := []copiedItem{}
	for rows.Next() {
		var item copiedItem
		if err := rows.Scan(&item.ID, &item.Label); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		copied = append(copied, item)
	}
	if err := rows.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(map[string]any{"copied": copied}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
