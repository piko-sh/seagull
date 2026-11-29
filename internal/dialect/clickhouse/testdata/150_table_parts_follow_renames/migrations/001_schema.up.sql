CREATE TABLE events (id Int64, label String, score Int64, INDEX score_index score TYPE minmax GRANULARITY 1, CONSTRAINT positive CHECK id >= 0) ENGINE = MergeTree ORDER BY id;
ALTER TABLE events ADD CONSTRAINT assumed ASSUME id > 0;
ALTER TABLE events DROP CONSTRAINT assumed;
ALTER TABLE events DROP CONSTRAINT IF EXISTS missing;
ALTER TABLE events RENAME COLUMN score TO points;
ALTER TABLE events DROP CONSTRAINT positive;
ALTER TABLE events DROP INDEX score_index;
ALTER TABLE events DROP COLUMN points;
