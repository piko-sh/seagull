CREATE TABLE events (id Int64, label Nullable(String), score Int64, INDEX score_index score TYPE minmax GRANULARITY 1, CONSTRAINT positive CHECK id >= 0) ENGINE = MergeTree ORDER BY id COMMENT 'first';
ALTER TABLE events MODIFY COMMENT 'events seen';
CREATE TABLE events_copy AS events;
CREATE TABLE events_memory AS events ENGINE = Memory;
ALTER TABLE events_copy DROP INDEX score_index;
CREATE TABLE staged (id UInt8, note String) ENGINE = Memory;
CREATE VIEW staged_view AS SELECT 1 AS one;
EXCHANGE TABLES events_memory AND staged;
EXCHANGE TABLES staged_view AND events_copy;
