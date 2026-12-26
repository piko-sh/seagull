CREATE TABLE berths (
    id bigint PRIMARY KEY,
    taken_by text,
    depth bigint NOT NULL
);

CREATE TABLE moorings (
    id bigint PRIMARY KEY,
    taken_by text
);

CREATE TABLE shifts (
    id bigint PRIMARY KEY,
    next bigint
);
