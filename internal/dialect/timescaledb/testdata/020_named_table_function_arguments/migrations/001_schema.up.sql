CREATE TABLE visits (
    id bigint PRIMARY KEY,
    visitor text,
    visited timestamptz NOT NULL
);

CREATE FUNCTION latest(since timestamptz, most integer DEFAULT 5) RETURNS TABLE (id bigint) LANGUAGE sql AS $$
    SELECT visits.id FROM visits WHERE visited >= since LIMIT most
$$;
