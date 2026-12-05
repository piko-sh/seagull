CREATE TABLE plain (id Int64) ENGINE = MergeTree ORDER BY id;
CREATE TABLE cached (id Int64) ENGINE = Memory;
CREATE TABLE discarded (id Int64) ENGINE = Null;
CREATE TABLE local_rows (id Int64) ENGINE = File(CSV);
CREATE TABLE buffered (id Int64) ENGINE = Buffer(default, plain, 1, 10, 100, 10000, 1000000, 10000000, 100000000);
