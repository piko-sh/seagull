CREATE TABLE archive (id INTEGER NOT NULL);
DROP TABLE archive bogus;
CREATE INDEX archive_id ON archive (id) bogus;
CREATE SEQUENCE broken START 1 bogus;
