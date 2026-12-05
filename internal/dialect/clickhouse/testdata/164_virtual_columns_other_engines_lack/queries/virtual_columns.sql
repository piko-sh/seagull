-- sgl.query(name: NoPartitionValue, command: many)
SELECT id, _partition_value FROM plain;

-- sgl.query(name: NoPathOnMergeTree, command: many)
SELECT id, _path FROM plain;

-- sgl.query(name: NoShardOnMergeTree, command: many)
SELECT id, _shard_num FROM plain;

-- sgl.query(name: NoPartOnMemory, command: many)
SELECT id, _part FROM cached;

-- sgl.query(name: NoTableOnNull, command: many)
SELECT id, _table FROM discarded;

-- sgl.query(name: NoPartOnFile, command: many)
SELECT id, _part FROM local_rows;

-- sgl.query(name: NoDatabaseOnBuffer, command: many)
SELECT id, _database FROM buffered;
