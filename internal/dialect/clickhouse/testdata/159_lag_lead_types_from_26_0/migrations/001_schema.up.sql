CREATE TABLE readings (id UInt32, value Int32, spare Nullable(Int32)) ENGINE = MergeTree ORDER BY id;
