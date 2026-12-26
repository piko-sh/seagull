CREATE TABLE visits (
    id BIGINT PRIMARY KEY,
    visitor VARCHAR,
    visited TIMESTAMPTZ NOT NULL
);

CREATE MACRO visits_since(moment) AS TABLE SELECT id, visitor FROM visits WHERE visited >= moment;

CREATE MACRO visits_by(who, most := 5) AS TABLE
    WITH theirs AS (SELECT v.id FROM visits AS v WHERE v.visitor = who)
    SELECT id FROM theirs LIMIT most;

CREATE MACRO recent_visitors(moment) AS TABLE SELECT visitor FROM visits_since(moment);

CREATE MACRO echoed(anything) AS TABLE SELECT anything AS anything;

CREATE MACRO visits_maybe_by(who) AS TABLE SELECT id FROM visits WHERE who IS NULL OR visitor = who;

CREATE MACRO visits_named(who) AS TABLE SELECT id FROM visits_by(who => who, most => 3);

CREATE MACRO visits_deeper_than(depth) AS TABLE SELECT id FROM visits WHERE visits.metres > depth;

ALTER TABLE visits ADD COLUMN metres DOUBLE;
