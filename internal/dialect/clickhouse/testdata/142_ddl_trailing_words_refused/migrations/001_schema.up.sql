CREATE TABLE archive (id UInt64) ENGINE = Memory;
DROP TABLE archive bogus;
CREATE INDEX archive_id ON archive (id) bogus;
CREATE TABLE extra (id UInt64) ENGINE = MergeTree ORDER BY id bogus;
