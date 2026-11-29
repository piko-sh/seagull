CREATE TABLE harbours (id int NOT NULL, name text NOT NULL);
CREATE FUNCTION harbour_ids() RETURNS SETOF int LANGUAGE sql AS 'SELECT id FROM harbours';
CREATE TYPE buoy AS (height int);
CREATE FUNCTION harbour_buoys() RETURNS SETOF buoy LANGUAGE sql AS 'SELECT 17';
