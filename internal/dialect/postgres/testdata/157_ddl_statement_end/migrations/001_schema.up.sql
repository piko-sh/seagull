CREATE TABLE readings (id int NOT NULL, sensor text, taken date NOT NULL, value numeric) PARTITION BY RANGE (taken) WITH (fillfactor = 90);
CREATE TABLE readings_2026 PARTITION OF readings FOR VALUES FROM ('2026-01-01') TO ('2027-01-01');
CREATE UNIQUE INDEX readings_sensor ON readings (sensor, taken) INCLUDE (value) NULLS NOT DISTINCT WHERE sensor IS NOT NULL;
CREATE VIEW recent AS SELECT id, sensor FROM readings WITH LOCAL CHECK OPTION;
CREATE MATERIALIZED VIEW totals AS SELECT sensor, count(*) AS n FROM readings GROUP BY sensor WITH NO DATA;
CREATE SEQUENCE reading_numbers AS bigint INCREMENT BY 10 START WITH 100 NO CYCLE OWNED BY readings.id;
