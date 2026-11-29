---
title: Roll back or target a migration version
description: Inspect status and the down SQL before choosing the target. Use a disposable
  database to exercise the complete path first.
section: How-to guides
subsection: Migrations
order: 900
---

# Roll back or target a migration version

Rolling back runs down SQL against real data, so inspect the applied versions and the down SQL before you choose a target. Then exercise the complete path on a disposable database, including an application query that uses the resulting schema.

The steps below use `sgl migrate`. From Go, the `Migrator` in `seagull.sh/seagull/sdk/migrate` has the same operations, `Status`, `Down`, `DownTo`, `UpTo`, `Up` and `To`, over the backend from the database's `migrate_backend_*` provider, and the errors named below are in that package.

## Choose which versions should change

Start with `sgl migrate status` to see which versions are applied. From there, `sgl migrate down 1` rolls back the newest applied version, and `sgl migrate to V` moves towards the numeric target V, applying up files or rolling back newer versions as needed.

Review every down file the operation will need, and check that the application deployed alongside the change can still use the target schema. A missing down file stops the operation with `migrate.NoDownMigrationError`, and a down file that exists still needs review for destructive effects.

If `status` shows a dirty migration, which an earlier run left part-way, the rollback is refused with `migrate.ErrDirtyRollback` and nothing runs. Finish it with `sgl migrate up`, or record what ran with `sgl migrate repair`, then roll back, as [recovery](recover-migration.md) describes.

## Run and verify the rollback

After reviewing one version's down SQL, run:

```sh
sgl migrate down 1
sgl migrate status
```

Then check the command's error and the resulting history. Transaction support varies by backend, so a failed down operation can leave SQL effects without a complete rollback. Inspect the database before retrying, as described in [recovery](recover-migration.md).

To reapply a rolled-back version, run `sgl migrate up`. This reruns its up SQL but does not recover application data that the down SQL deleted, so prefer a new forward migration when the old effects cannot safely be reversed.

See the [runtime reference](../reference/migration-runtime.md) for target semantics and backend transaction limits.
