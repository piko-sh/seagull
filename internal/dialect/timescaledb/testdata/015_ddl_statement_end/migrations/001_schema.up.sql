CREATE TABLE metrics (time timestamptz NOT NULL, device text NOT NULL, value double precision) WITH (tsdb.hypertable, tsdb.partition_column = 'time');
CREATE MATERIALIZED VIEW hourly WITH (timescaledb.continuous) AS SELECT time_bucket('1 hour', time) AS bucket, device, avg(value) AS mean FROM metrics GROUP BY bucket, device WITH NO DATA;
