CREATE EXTENSION IF NOT EXISTS timescaledb;
CREATE EXTENSION IF NOT EXISTS fuzzystrmatch;
CREATE TABLE readings (time timestamptz NOT NULL, device text NOT NULL, value int NOT NULL);
CREATE TABLE labels (label varchar(0));
CREATE TABLE devices (id bigint PRIMARY KEY, name text NOT NULL, INDEX devices_by_name (name));
CREATE VIEW IF NOT EXISTS recent_readings AS SELECT time, device FROM readings;
