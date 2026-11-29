CREATE TABLE notes (id Int64, score Nullable(Int64) DEFAULT 5, body Nullable(String), amount Nullable(Decimal(18, 4))) ENGINE = MergeTree ORDER BY id;
ALTER TABLE notes MODIFY COLUMN score Int64;
ALTER TABLE notes MODIFY COLUMN body String DEFAULT '';
ALTER TABLE notes MODIFY COLUMN amount Nullable(Decimal(18, 2));
