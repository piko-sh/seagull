CREATE SCHEMA app;
CREATE TYPE app."int4" AS ENUM ('warm', 'cold');
CREATE TABLE app."text" (v integer NOT NULL);

CREATE TABLE app.enums (
    e app."int4",
    es app."int4"[],
    n pg_catalog.int4,
    s pg_catalog.text
);
