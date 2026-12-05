CREATE TABLE docs (id INT PRIMARY KEY, body JSONB, tags STRING[]);
CREATE INVERTED INDEX docs_body_idx ON docs (body);
CREATE INDEX docs_tags_idx ON docs USING GIN (tags);
CREATE INVERTED INDEX ON docs (tags);
CREATE INVERTED INDEX ON docs (body);
CREATE INVERTED INDEX IF NOT EXISTS docs_body_idx ON docs (body);
