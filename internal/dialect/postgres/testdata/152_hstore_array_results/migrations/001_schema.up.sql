CREATE EXTENSION IF NOT EXISTS hstore;
CREATE TABLE settings (id bigint PRIMARY KEY, attributes hstore NOT NULL);
