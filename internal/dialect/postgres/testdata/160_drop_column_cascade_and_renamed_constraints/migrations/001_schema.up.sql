CREATE TABLE authors (id int PRIMARY KEY, handle text UNIQUE);
CREATE TABLE posts (
    id int NOT NULL,
    author_handle text REFERENCES authors (handle),
    author_id int REFERENCES authors,
    score int,
    CONSTRAINT posts_key PRIMARY KEY (id),
    CONSTRAINT score_positive CHECK (score > 0)
);
ALTER TABLE authors DROP COLUMN handle CASCADE;
ALTER TABLE posts RENAME CONSTRAINT score_positive TO score_above_zero;
ALTER TABLE posts ADD CONSTRAINT score_positive CHECK (score < 1000);
ALTER TABLE posts RENAME CONSTRAINT posts_key TO posts_primary;
ALTER TABLE posts DROP CONSTRAINT posts_primary;
ALTER TABLE posts ALTER COLUMN id DROP NOT NULL;
CREATE INDEX posts_key ON posts (score);
