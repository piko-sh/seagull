CREATE TABLE tagged (id Int64, tags Map(String, Int64), weights Map(String, Array(Float64)), named Map(UInt8, Nullable(String)), flags Map(Bool, Bool)) ENGINE = MergeTree ORDER BY id;
