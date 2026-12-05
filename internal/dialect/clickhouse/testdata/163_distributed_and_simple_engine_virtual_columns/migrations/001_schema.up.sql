CREATE TABLE local_items (id Int64) ENGINE = MergeTree ORDER BY id;
CREATE TABLE all_items (id Int64) ENGINE = Distributed(default, default, local_items);
CREATE TABLE cached_items (id Int64) ENGINE = Memory;
CREATE TABLE logged_items (id Int64) ENGINE = Log;
CREATE TABLE merged_items (id Int64) ENGINE = Merge(default, '^local_items$');
CREATE TABLE buffered_items (id Int64) ENGINE = Buffer(default, local_items, 1, 10, 100, 10000, 1000000, 10000000, 100000000);
