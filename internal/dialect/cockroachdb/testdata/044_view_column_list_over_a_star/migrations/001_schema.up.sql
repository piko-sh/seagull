CREATE TABLE berths (id INTEGER PRIMARY KEY, pontoon INTEGER NOT NULL);
CREATE VIEW surplus (a, b, c) AS SELECT * FROM berths;
CREATE VIEW short (a) AS SELECT * FROM berths;
CREATE VIEW qualified (a, b, c) AS SELECT berths.* FROM berths;
CREATE VIEW renamed (berth, pontoon_number) AS SELECT * FROM berths;
