CREATE TABLE events (id UInt64, small UInt8, wide Int64, maybe Nullable(Int32), happened DateTime, precise DateTime64, address String) ENGINE = MergeTree ORDER BY id;
