CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE TABLE places (id bigint PRIMARY KEY, label text NOT NULL, stock integer NOT NULL, query tsquery NOT NULL, spot point NOT NULL);
