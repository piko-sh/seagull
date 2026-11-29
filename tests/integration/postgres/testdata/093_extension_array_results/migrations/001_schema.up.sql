CREATE EXTENSION IF NOT EXISTS hstore;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE TABLE settings (id bigint PRIMARY KEY, label text NOT NULL, attributes hstore NOT NULL);
