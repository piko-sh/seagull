CREATE TABLE marks (
    id UInt64,
    `index` UInt64,
    `constraint` String,
    `projection` String,
    label String,
    INDEX label_filter label TYPE bloom_filter GRANULARITY 1,
    CONSTRAINT positive_id CHECK id > 0,
    PROJECTION by_label (SELECT id ORDER BY label)
) ENGINE = MergeTree ORDER BY id;

CREATE TABLE added (id UInt64) ENGINE = MergeTree ORDER BY id;
ALTER TABLE added ADD COLUMN index UInt64;
ALTER TABLE added ADD COLUMN constraint String;
ALTER TABLE added ADD COLUMN projection String;
