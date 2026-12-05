CREATE TABLE archive (id int NOT NULL);
DROP TABLE archive bogus;
CREATE INDEX archive_id ON archive (id) bogus;
CREATE VIEW broken AS SELECT 1 AS one WITH DATA;
CREATE TABLE extra (id int) bogus;
