CREATE TABLE berths (
    id bigint PRIMARY KEY,
    taken_by varchar(64),
    depth bigint NOT NULL
);

CREATE TABLE moorings (
    id bigint PRIMARY KEY,
    taken_by varchar(64)
);
