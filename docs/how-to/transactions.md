---
title: Run queries in a transaction
description: "Use RunInTx for a callback whose nil result commits and whose error rolls back."
section: How-to guides
subsection: Connections
order: 530
---

# Run queries in a transaction

When several generated queries must commit together or not at all, run them through `RunInTx`. If the application already owns a transaction, use `WithTx` to direct the queries to it instead. Both helpers are available with database/sql and pgx, but native ClickHouse has neither.

## Commit a group of queries together

Create `Queries` from your connection, then pass `RunInTx` a callback that uses the transaction-bound value it receives and returns an error as soon as an operation fails. In the [SQLite transfer example](../../examples/sqlite/023_transactions), crediting the recipient and debiting the sender belong to the same transaction:

```go
func transfer(ctx context.Context, database *sql.DB, queries *store.Queries, from, to, amount int64) error {
	return queries.RunInTx(ctx, database, func(inTransaction *store.Queries) error {
		if err := inTransaction.Deposit(ctx, store.DepositParams{Amount: amount, ID: to}); err != nil {
			return err
		}
		return inTransaction.Withdraw(ctx, store.WithdrawParams{Amount: amount, ID: from})
	})
}
```

`RunInTx` begins the transaction and commits when the callback returns nil, so if the debit fails, it rolls back the credit too. Check the returned error, which can also report a failure to begin, commit or roll back the transaction. The [generated Go reference](../reference/generated-go.md) describes how a failed rollback is reported.

Every operation in the callback must use `inTransaction`, because a call on the original `queries` still uses the original connection and falls outside this transaction.

## Use a transaction the application already owns

When another part of the application begins a transaction, bind the generated queries to it:

```go
	inTransaction := queries.WithTx(transaction)
```

Call the generated methods on that value, and leave commit and rollback to the code that began the transaction. The example's [openAccounts function](../../examples/sqlite/023_transactions/example.go) shows `BeginTx`, deferred rollback and explicit commit around two account inserts.

What `RunInTx` takes depends on the driver. With database/sql it takes the `*sql.DB` that begins the transaction, and with pgx it takes a generated `DBTX`, such as a pool or connection. A prepared database/sql wrapper keeps its prepared statements in the transaction, so pass `prepared.UnderlyingDB()` to `RunInTx` as the [preparation guide](prepared-statements.md) shows.

## Check the rollback path

The rollback path is the one most likely to go untested, so exercise a failure after an earlier query has succeeded, then check that none of the transaction's changes remain. The [example test](../../examples/sqlite/023_transactions/main_test.go) transfers more than the sender owns and verifies unchanged balances after the error. To run it from the repository root:

```sh
cd examples/sqlite/023_transactions
go test .
```

See the [generated API reference](../reference/generated-go.md#queriergo) for driver signatures and wrapper behaviour.
