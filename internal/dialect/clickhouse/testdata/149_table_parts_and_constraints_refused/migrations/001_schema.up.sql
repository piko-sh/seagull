CREATE TABLE events (id Int64, label String, score Int64, INDEX score_index score TYPE minmax GRANULARITY 1, PROJECTION by_label (SELECT label, count() GROUP BY label), CONSTRAINT positive CHECK id >= 0) ENGINE = MergeTree ORDER BY id;
COMMENT ON TABLE events IS 'events seen';
ALTER TABLE events DROP COLUMN score;
ALTER TABLE events DROP COLUMN label;
ALTER TABLE events RENAME COLUMN label TO title;
ALTER TABLE events DROP CONSTRAINT missing;
CREATE TABLE copied AS absent;
