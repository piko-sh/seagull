-- sgl.query(name: Shards, command: many)
SELECT id, _shard_num, _table, _database FROM all_items;

-- sgl.query(name: CachedTables, command: many)
SELECT id, _table, _database FROM cached_items;

-- sgl.query(name: LoggedTables, command: many)
SELECT id, _table FROM logged_items;

-- sgl.query(name: MergedTables, command: many)
SELECT id, _database FROM merged_items;

-- sgl.query(name: BufferedTables, command: many)
SELECT id, _table FROM buffered_items;
