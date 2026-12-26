CREATE TABLE folders (
    digest BLOB NOT NULL PRIMARY KEY,
    name TEXT NOT NULL
);

CREATE TABLE notes (
    id INTEGER NOT NULL PRIMARY KEY,
    folder BLOB NOT NULL REFERENCES folders (digest),
    title TEXT,
    body TEXT
);

INSERT INTO folders (digest, name) VALUES (x'00FF', 'first'), (x'01', 'second');
INSERT INTO notes (id, folder, title, body) VALUES
    (1, x'00FF', NULL, 'untitled'),
    (2, x'00FF', NULL, NULL),
    (3, x'00FF', 'titled', NULL);

CREATE TABLE parcels (
    id INTEGER NOT NULL PRIMARY KEY,
    region TEXT,
    seal BLOB
);

CREATE TABLE stops (
    id INTEGER NOT NULL PRIMARY KEY,
    parcel INTEGER NOT NULL REFERENCES parcels (id)
);

INSERT INTO parcels (id, region, seal) VALUES
    (1, 'north', x'0A'), (2, NULL, NULL), (3, 'north', x'0A'), (4, NULL, x''), (5, 'south', NULL);
INSERT INTO stops (id, parcel) VALUES (10, 1), (20, 2), (30, 3), (40, 4), (50, 5);
