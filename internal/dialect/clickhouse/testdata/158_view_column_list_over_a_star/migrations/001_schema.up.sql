CREATE TABLE berths (id Int32, pontoon Int32) ENGINE = MergeTree ORDER BY id;
CREATE VIEW renamed (berth, pontoon_number) AS SELECT * FROM berths;
CREATE VIEW listed (berth, pontoon_number) AS SELECT id, pontoon FROM berths;
