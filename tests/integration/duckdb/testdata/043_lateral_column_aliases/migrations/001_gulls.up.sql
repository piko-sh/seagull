CREATE TABLE gulls (
    id       INTEGER PRIMARY KEY,
    name     VARCHAR NOT NULL,
    wingspan DOUBLE,
    weight   DECIMAL(6, 2) NOT NULL,
    lifespan INTERVAL NOT NULL,
    notes    JSON
);

INSERT INTO gulls VALUES
    (1, 'herring', 1.40, 1.25, INTERVAL 30 YEAR, '{"colour": "grey"}'),
    (2, 'kittiwake', NULL, 0.40, INTERVAL 6 MONTH, NULL);
