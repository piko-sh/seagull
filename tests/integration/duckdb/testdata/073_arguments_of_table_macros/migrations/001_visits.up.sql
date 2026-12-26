CREATE TABLE visits (
    id INTEGER PRIMARY KEY,
    visitor VARCHAR,
    visited TIMESTAMPTZ NOT NULL
);

CREATE TABLE bookings (
    id INTEGER PRIMARY KEY,
    visitor INTEGER,
    guest VARCHAR
);

INSERT INTO visits VALUES
    (1, 'gannet', '2024-03-03 00:00:00+00'),
    (2, 'puffin', '2025-06-09 00:00:00+00'),
    (3, 'gannet', '2025-10-01 00:00:00+00'),
    (4, NULL, '2025-11-01 00:00:00+00');

INSERT INTO bookings VALUES (10, 1, 'tern'), (11, 2, 'gannet');

CREATE MACRO visits_since(moment) AS TABLE SELECT id FROM visits WHERE visited >= moment;

CREATE MACRO visits_by(who, most := 5) AS TABLE
    WITH theirs AS (SELECT v.id FROM visits AS v WHERE v.visitor = who)
    SELECT id FROM theirs ORDER BY id LIMIT most;
