---
title: Create, apply and roll back migrations
description: Create a new version with migrate new, edit its up/down SQL, validate,
  inspect status, and apply up. Use down or to only after reviewing which versions
  will change in a disposable database.
section: How-to guides
subsection: Migrations
order: 580
---

# Create, apply and roll back migrations

Each schema change you make should live in a new migration version, which you review, validate against the recorded history and apply in version order. Write a down file for it only when that file can safely reverse the version's effects.

## Create the up and down files

Start each change by asking `sgl` for the next numbered pair of files. From the configured project, run:

```sh
sgl migrate new add_home_port
```

Edit the generated `.up.sql` and `.down.sql` files under the configured migration directory. Seagull treats only files named `NNN_name.up.sql` and `NNN_name.down.sql` as migrations and reports any other SQL file there as Q048. The down file is optional, although without it that version cannot be rolled back.

For a change that destroys information, do not invent a rollback that claims to restore it. The [lifecycle example](../../examples/sqlite/028_migration_lifecycle) lower-cases and trims every species name, which loses the original spelling, so it deliberately leaves this migration without a down file:

```sql
UPDATE sightings SET species = lower(trim(species));
```

## Apply and inspect the new version

Once the SQL is written, test it against a disposable database, then inspect the destination and apply it:

```sh
sgl migrate status
sgl migrate validate
sgl migrate up
sgl migrate status
```

`validate` checks applied files against their recorded checksums, but it does not prove that pending SQL will succeed. After `up`, test a representative query, and run `sgl generate` if the schema change affects generated code, because generating code never applies migrations and applying them never regenerates code.

If your application migrates from Go, `UpTo` applies pending versions up to and including the target. The example uses it to apply only its first version before inserting data:

```go
	applied, err := migrator.UpTo(ctx, 1)
	if err != nil {
		return fmt.Errorf("migrating to version 1: %w", err)
	}
```

## Review the rollback before running it

A rollback runs down SQL against live data, so inspect the relevant down files first and check that the deployed application can use the older schema. `sgl migrate down 1` rolls back the newest applied version, and `sgl migrate to V` moves towards a target. Neither rolls back while `status` shows a dirty migration, so resolve that through [interrupted-run recovery](recover-migration.md) first. Follow [rollback targets](rollback-target.md) for the complete operation and its data-loss limits.

Seagull checksums every applied file, so keep applied files unchanged. Restore an accidental edit, and describe a new change in another migration rather than rewriting history. Follow [checksum investigation](checksum-mismatches.md) or [interrupted-run recovery](recover-migration.md) when the recorded state needs attention.

The [working example](../../examples/sqlite/028_migration_lifecycle) includes connection setup and tests. From the repository root, run:

```sh
cd examples/sqlite/028_migration_lifecycle
go test .
```
