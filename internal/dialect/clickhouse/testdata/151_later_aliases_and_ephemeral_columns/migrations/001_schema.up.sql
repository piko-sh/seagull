CREATE TABLE readings (id Int64, x String, raw Int64 EPHEMERAL, doubled Int64 DEFAULT raw * 2) ENGINE = MergeTree ORDER BY id;
