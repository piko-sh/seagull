CREATE TABLE events (id UInt64, day Date, label String) ENGINE = MergeTree PARTITION BY day ORDER BY id;
CREATE TABLE counters (id UInt64, hits UInt32) ENGINE = ReplacingMergeTree(hits) ORDER BY id;
