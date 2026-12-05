CREATE TYPE mood AS ENUM ('happy', 'sad');

-- sgl.column(people.last_note, type: mood)
CREATE TABLE people (
    id INTEGER PRIMARY KEY,
    feeling mood NOT NULL,
    note VARCHAR NOT NULL,
    last_note VARCHAR
);
