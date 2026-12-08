CREATE TABLE items (
    id UInt64,
    label String,
    price Int32
) ENGINE = MergeTree ORDER BY id;

CREATE TABLE items_archive (
    id UInt64,
    label String,
    price Int32
) ENGINE = MergeTree ORDER BY id;
