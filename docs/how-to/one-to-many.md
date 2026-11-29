---
title: Collect one-to-many results
description: "Select the parent and child columns, declare the embed and identify the parent key with group_by."
section: How-to guides
subsection: Results
order: 460
---

# Collect one-to-many results

A join between a parent and its children repeats the parent on every row, but your code usually wants each parent once with a slice of its children. Declare the two objects with `sgl.embed` and name the parent’s source key with `group_by`, and Seagull collects the rows for you.

## Select the parent key and child columns

The [migration](../../examples/sqlite/016_one_to_many/db/migrations/0001_orders.up.sql) gives each line an order ID. Add a grouped query that keeps orders with no lines:

```sql
-- sgl.query(ListOrders, many, group_by: orders.id)
-- sgl.embed(orders)
-- sgl.embed(order_lines)
SELECT orders.id, orders.customer, order_lines.id, order_lines.dish, order_lines.quantity
FROM orders
LEFT JOIN order_lines ON order_lines.order_id = orders.id
ORDER BY orders.id, order_lines.id;
```

`group_by: orders.id` identifies the parent but does not add SQL aggregation. Select the parent key and a non-null identifying child column, such as its primary key, so that Seagull can tell a parent with no children from a child whose values are NULL.

## Iterate the child slice

Run `sgl generate` and construct `store.New(database)`. The generated row has an `Orders` object and an `OrderLines` slice:

```go
	orders, err := queries.ListOrders(ctx)
	if err != nil {
		return fmt.Errorf("listing orders: %w", err)
	}
	for _, order := range orders {
		fmt.Fprintf(output, "order %d for %s\n", order.Orders.ID, order.Orders.Customer)
		if len(order.OrderLines) == 0 {
			fmt.Fprintln(output, "  nothing ordered yet")
		}
		for _, line := range order.OrderLines {
			fmt.Fprintf(output, "  %d x %s\n", line.Quantity.V, line.Dish.V)
		}
	}
```

An order with no matched line has an empty child collection, so it remains available to the caller without a separate query.

## Check parents with several and no children

From the Seagull repository root, run the grouped-join example:

```sh
cd examples/sqlite/016_one_to_many
go test .
```

The test supplies its own inputs, so it needs no setup. The example's [caller](../../examples/sqlite/016_one_to_many/example.go) shows the exact Go API, and its [test](../../examples/sqlite/016_one_to_many/main_test.go) holds the assertions and failure handling.

The complete example produces:

```text
order 1 for Steven
  2 x cod and chips
  1 x mushy peas
  3 x pickled egg
order 2 for Gwen
  1 x chips
order 3 for Jago
  nothing ordered yet
```

## Keep the grouping key and ordering explicit

Qualify `group_by` with the source table name, not the Go name chosen with `as:`. Keep `ORDER BY` explicit when parent or child order matters, as this query does by ordering on both identifiers.

See the [directives reference](../reference/directives.md) for the complete contract. The [example browser](https://seagull.sh/examples/) has variants of this example for other engines, so copy their SQL rather than only changing the dialect name.
