CREATE TABLE metrics (time timestamptz NOT NULL, device text NOT NULL, value double precision) WITH (tsdb.hypertable, tsdb.partition_column = 'time');
CREATE TABLE archive (id int NOT NULL);
DROP TABLE archive bogus;
CREATE INDEX metrics_device ON metrics (device) bogus;
