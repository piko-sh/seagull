CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE TABLE places (id bigint PRIMARY KEY, label text NOT NULL, code varchar(20) NOT NULL);
