CREATE TABLE c (
    id Int64,
    v String,
    doubled Int64 MATERIALIZED id * 2
) ENGINE = MergeTree ORDER BY id;

CREATE TABLE a (
    id Int64,
    v String
) ENGINE = MergeTree ORDER BY id;
