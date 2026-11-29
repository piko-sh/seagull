CREATE TABLE archive (id INT8 NOT NULL PRIMARY KEY);
DROP TABLE archive bogus;
CREATE INDEX archive_id ON archive (id) bogus;
