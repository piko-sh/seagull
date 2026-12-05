CREATE TABLE hits (id UInt64, url String, at DateTime) ENGINE = MergeTree PARTITION BY toYYYYMM(at) ORDER BY (id, at) TTL at + INTERVAL 30 DAY SETTINGS index_granularity = 8192 COMMENT 'page hits';
CREATE INDEX hits_url ON hits (url) TYPE bloom_filter GRANULARITY 4;
CREATE VIEW recent_hits AS SELECT id, url FROM hits COMMENT 'last hits';
DROP TABLE IF EXISTS gone NO DELAY;
