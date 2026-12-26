CREATE TABLE berths (
    id UInt64,
    taken_by Nullable(String)
) ENGINE = MergeTree ORDER BY id;

CREATE TABLE moorings (
    id UInt64,
    taken_by Nullable(String)
) ENGINE = MergeTree ORDER BY id;

CREATE TABLE flags (
    id UInt64,
    distinct UInt8
) ENGINE = MergeTree ORDER BY id;
