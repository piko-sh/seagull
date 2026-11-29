CREATE TABLE boats (
    id INTEGER CONSTRAINT boat_key PRIMARY KEY,
    name TEXT CONSTRAINT boat_name UNIQUE,
    berth INT,
    crew INT CONSTRAINT crew_present NOT NULL DEFAULT 0,
    CONSTRAINT boat_berth UNIQUE (name, berth)
);
CREATE TABLE crews (id INT, CONSTRAINT crew_key PRIMARY KEY (id));
ALTER TABLE boats DROP CONSTRAINT boat_key;
ALTER TABLE boats DROP CONSTRAINT boat_name;
ALTER TABLE boats DROP CONSTRAINT boat_berth;
ALTER TABLE crews DROP CONSTRAINT crew_key;
ALTER TABLE boats DROP CONSTRAINT no_such_name;
ALTER TABLE boats DROP CONSTRAINT crew_present;
ALTER TABLE boats DROP CONSTRAINT crew_present;
CREATE TABLE moorings (
    id INTEGER PRIMARY KEY,
    label TEXT CONSTRAINT label_default DEFAULT 'none',
    code TEXT CONSTRAINT code_collation COLLATE NOCASE,
    depth INTEGER CONSTRAINT depth_generated AS (id * 2),
    pier INTEGER CONSTRAINT pier_crew REFERENCES crews (id),
    berth TEXT CONSTRAINT shared_default DEFAULT 'a',
    slip TEXT CONSTRAINT shared_default DEFAULT 'b'
);
ALTER TABLE moorings DROP COLUMN label;
ALTER TABLE moorings DROP CONSTRAINT label_default;
ALTER TABLE moorings RENAME COLUMN code TO tag;
ALTER TABLE moorings DROP COLUMN tag;
ALTER TABLE moorings DROP CONSTRAINT code_collation;
ALTER TABLE moorings DROP CONSTRAINT depth_generated;
ALTER TABLE moorings DROP COLUMN pier;
ALTER TABLE moorings DROP CONSTRAINT pier_crew;
ALTER TABLE moorings DROP CONSTRAINT shared_default;
ALTER TABLE moorings DROP CONSTRAINT shared_default;
ALTER TABLE moorings DROP CONSTRAINT shared_default;
