CREATE TABLE readings (k UInt32, v Int32) ENGINE = MergeTree ORDER BY k;
CREATE MATERIALIZED VIEW totals (k UInt32, total Int64) ENGINE = SummingMergeTree ORDER BY k AS SELECT k, sum(v) AS total FROM readings GROUP BY k;
CREATE MATERIALIZED VIEW reshaped (total Int32, k UInt64, note String) ENGINE = MergeTree ORDER BY k AS SELECT k, sum(v) AS total FROM readings GROUP BY k;
CREATE TABLE kept (k UInt32, total Int64) ENGINE = MergeTree ORDER BY k;
CREATE MATERIALIZED VIEW feeder TO kept (k UInt32) AS SELECT k, sum(v) AS total FROM readings GROUP BY k;
