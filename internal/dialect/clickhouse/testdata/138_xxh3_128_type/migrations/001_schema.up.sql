CREATE TABLE payloads (id UInt64, body String, note Nullable(String)) ENGINE = MergeTree ORDER BY id;
