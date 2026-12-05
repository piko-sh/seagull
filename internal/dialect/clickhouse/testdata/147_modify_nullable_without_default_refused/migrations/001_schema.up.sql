CREATE TABLE notes (id Int64, title Nullable(String)) ENGINE = MergeTree ORDER BY id;
ALTER TABLE notes MODIFY COLUMN title String;
