CREATE TABLE documents (
    id     INTEGER PRIMARY KEY,
    body   JSON NOT NULL,
    note   JSON,
    amount DECIMAL(8, 2) NOT NULL,
    span   INTERVAL NOT NULL,
    bodies JSON[]
);

INSERT INTO documents VALUES
    (1, '"a string"', NULL, 1.50, INTERVAL 90 MINUTE, ['"listed"'::JSON, '12345678901234567890'::JSON, NULL]),
    (2, '12345678901234567890', 'true', -0.05, INTERVAL 14 MONTH, NULL),
    (3, '{"nested": {"n": 12345678901234567890, "f": 1.10}, "list": [1, "two", null]}', 'null', 0, INTERVAL 0 DAY, []);
