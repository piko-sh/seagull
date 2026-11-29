-- sgl.query(name: PartsOfEvents, command: many)
SELECT id, _part, _part_index, _part_offset, _partition_id, _partition_value, _row_exists FROM events;

-- sgl.query(name: TablesOfCounters, command: many)
SELECT id, _table, _database, _part_uuid, _block_number FROM counters;

-- sgl.query(name: StarLeavesThemOut, command: many)
SELECT * FROM events;
