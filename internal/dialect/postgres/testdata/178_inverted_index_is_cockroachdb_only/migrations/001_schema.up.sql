CREATE TABLE docs (id int PRIMARY KEY, body jsonb);
CREATE INVERTED INDEX docs_body_idx ON docs (body);
