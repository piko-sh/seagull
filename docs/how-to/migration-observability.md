---
title: Use migration hooks and observability
description: "Observe migration progress and connect lifecycle events to application logging."
section: How-to guides
subsection: Migrations
order: 910
---

# Use migration hooks and observability

When your application needs to act at migration boundaries, such as logging which versions are pending, attach hooks to the migrator. For stage timing, add an observer, and for operational records, add a logger.

## Attach lifecycle hooks to the migrator

Pass hooks when you construct the migrator. This tested caller logs pending versions before the run and each applied version afterwards:

```go
	migrator, err := migrate.NewMigrator(database, backend, files, "db/migrations",
		migrate.WithBeforeRun(func(_ context.Context, pending migrate.MigrationRunHookContext) error {
			fmt.Fprintf(output, "migrating: %d pending, versions %v\n", pending.PendingCount, pending.PendingVersions)
			return nil
		}),
		migrate.WithAfterMigration(func(_ context.Context, migration migrate.MigrationHookContext) error {
			fmt.Fprintf(output, "  applied %04d %s\n", migration.Version, migration.Name)
			return nil
		}),
	)
	if err != nil {
		return err
	}
```

Then call `migrator.Up(ctx)` and check its result. `WithBeforeMigration` and `WithAfterRun` cover the other two boundaries, and the constructor refuses a nil hook with an error matching `seagull.ErrInvalidConfig`. A hook that returns an error stops the run. A hook that panics stops it too, but the panic does not escape the runner. Instead the run returns a `*migrate.HookPanicError` that matches `seagull.ErrPanic` and carries the panic value, while the stack is logged once, at warning level, in a `recovered a panic` record whose `operation`, `panic` and `stack` attributes hold the hook's name, the panic value and the stack. Because hooks run outside any extra transaction, a failed after-hook does not undo SQL that has already committed. Use hooks to observe or gate work, and do not treat a log message as proof that database effects rolled back.

## Attach stage timing and operational logging

To time each stage and keep operational records, supply an `ObserverPort` from `seagull.sh/seagull/sdk/observe` and a `*slog.Logger` through migration options. The [observability example](../../examples/embedding/051_generator_observability) uses both on its migrator:

```go
	migrator, err := migrate.NewMigrator(database, migrate_backend_sqlite.New(), project, "db/migrations",
		migrate.WithObserver(observer),
		migrate.WithLogger(logger),
	)
	if err != nil {
		return err
	}
```

A logger carried by the context wins over `WithLogger`, and without either the runner logs through `slog.Default()`. Observers work the other way round, so the runner uses the observer carried by the context only when `WithObserver` is absent. Whichever logger you choose, keep connection credentials out of its records.

Watch for warning records, because they mark what an operator should look at. They include `recovered a panic` from a hook or a custom backend's callback, `best-effort statement progress update failed` when a resume checkpoint could not be written, and `applied_at could not be read, so the zero time is reported in its place`, logged once per read of the history with the `table`, the number of `rows` affected and the `first_version` among them. A failed transaction rollback is not logged, because it is joined to the error that the call returns.

The same options can be passed to `migrate.NewMigratorFor` and to the seeder constructors, `NewSeeder` and `NewSeederFor`, though seeders ignore migration-only hooks. The [observe API](../reference/observe-api.md) describes how to implement stage timing and the [migrate API](../reference/migrate-api.md) gives the callback signatures. Lock acquisition is configured separately, as [configure locks](configure-locks.md) shows.
