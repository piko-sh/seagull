CREATE TABLE pairs (id Int64, named Tuple(a Int64, b Nullable(String)), plain Tuple(UInt8, String), maybe Nullable(Int64)) ENGINE = MergeTree ORDER BY id;
