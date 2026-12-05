package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"

	"case_runner/db"
)

func outcome(value any, err error) any {
	if err != nil {
		return map[string]string{"error": err.Error()}
	}
	return value
}

type recordingDB struct {
	db.DBTX
	query string
	args  []any
}

func (db *recordingDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	db.query, db.args = query, args
	return db.DBTX.QueryContext(ctx, query, args...)
}

func (db *recordingDB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	db.query, db.args = query, args
	return db.DBTX.QueryRowContext(ctx, query, args...)
}

func main() {
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)

	ctx := context.Background()
	for _, statement := range []string{
		fmt.Sprintf("SET search_path TO %s", os.Getenv("DATABASE_SCHEMA")),
		`INSERT INTO items (id, tags, other) VALUES (1, '{b}', '{z}'), (2, '{a}', '{a}'), (3, '{a}', '{y}')`,
	} {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	recorder := &recordingDB{DBTX: conn}
	queries := db.New(recorder)
	ordered, orderedErr := queries.OrderedTags(ctx)
	distinct, distinctErr := queries.DistinctTags(ctx)
	union, unionErr := queries.UnionTags(ctx)
	grouped, groupedErr := queries.GroupedTags(ctx)

	result := map[string]any{
		"ordered_tags":  outcome(ordered, orderedErr),
		"distinct_tags": outcome(distinct, distinctErr),
		"union_tags":    outcome(union, unionErr),
		"grouped_tags":  outcome(grouped, groupedErr),
	}

	result["alias_page"] = outcome(queries.GroupedAlias(ctx))
	result["group_order"] = outcome(queries.BrowseGroups().All(ctx))
	result["group_count"] = outcome(queries.BrowseGroups().Limit(1).Count(ctx))
	result["group_where"] = outcome(queries.BrowseGroups().Where("g", "=", "{a}").All(ctx))
	result["group_where_count"] = outcome(queries.BrowseGroups().Where("g", "=", "{a}").Count(ctx))
	result["picked_groups"] = outcome(queries.PickedGroups().All(ctx))
	result["picked_order"] = outcome(queries.PickedGroups().OrderBy("g", "ASC").Limit(1).All(ctx))
	result["picked_count"] = outcome(queries.PickedGroups().Count(ctx))

	result["bound_groups"] = outcome(queries.BoundGroups(1).Where("g", "=", "{a}").OrderBy("g", "DESC").Limit(1).All(ctx))
	result["bound_sql"], result["bound_args"] = recorder.query, recorder.args
	result["bound_count"] = outcome(queries.BoundGroups(1).Where("g", "=", "{a}").Count(ctx))
	result["bound_count_sql"], result["bound_count_args"] = recorder.query, recorder.args

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
