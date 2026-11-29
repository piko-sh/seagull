CREATE TABLE boats (id Int32, name String) ENGINE = MergeTree ORDER BY id;
CREATE VIEW boat_names AS SELECT name FROM boats;
CREATE VIEW boat_names AS SELECT id FROM boats;
CREATE OR REPLACE VIEW boat_names AS SELECT name, id FROM boats;
CREATE TABLE boat_names (x Int32) ENGINE = Memory;
CREATE VIEW boats AS SELECT 1 AS x;
CREATE FUNCTION berth AS (x) -> x + 1;
CREATE FUNCTION berth AS (x) -> x + 2;
CREATE OR REPLACE FUNCTION berth AS (x) -> x + 3;
