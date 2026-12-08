CREATE TABLE items (id INTEGER NOT NULL PRIMARY KEY, name TEXT NOT NULL, code TEXT);
CREATE UNIQUE INDEX items_lower_name ON items (lower(name));
