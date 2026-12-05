CREATE TABLE harbours (id int NOT NULL, name text NOT NULL);
CREATE FUNCTION harbour_ids() RETURNS SETOF int LANGUAGE sql AS 'SELECT id FROM harbours';
