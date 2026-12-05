CREATE TABLE pairs (id Int64, p Tuple(String, Int64)) ENGINE = MergeTree ORDER BY id;
