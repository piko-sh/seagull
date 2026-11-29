CREATE TABLE items (id bigint PRIMARY KEY, score bigint NOT NULL);

CREATE FUNCTION bump_score() RETURNS bigint LANGUAGE sql VOLATILE AS 'UPDATE items SET score = score + 1 RETURNING 1';

CREATE FUNCTION read_score() RETURNS bigint LANGUAGE sql STABLE AS 'SELECT max(score) FROM items';
