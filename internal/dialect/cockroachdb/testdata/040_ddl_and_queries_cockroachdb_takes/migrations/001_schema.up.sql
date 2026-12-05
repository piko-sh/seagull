CREATE EXTENSION IF NOT EXISTS fuzzystrmatch;
CREATE TABLE authors (id INT8 PRIMARY KEY, handle STRING UNIQUE, surname STRING NOT NULL);
CREATE TABLE posts (
    id INT8 PRIMARY KEY,
    author_handle STRING REFERENCES authors (handle),
    author_id INT8 NOT NULL REFERENCES authors,
    score INT8 NOT NULL,
    weight DECIMAL NOT NULL,
    ratio FLOAT8 NOT NULL,
    CONSTRAINT score_positive CHECK (score > 0),
    INDEX posts_by_score (score)
);
ALTER TABLE authors DROP COLUMN handle CASCADE;
ALTER TABLE posts RENAME CONSTRAINT score_positive TO score_above_zero;
ALTER TABLE posts ADD CONSTRAINT score_positive CHECK (score < 1000);
ALTER TABLE posts RENAME CONSTRAINT score_positive TO score_positive;
CREATE VIEW recent_posts AS SELECT id FROM posts;
CREATE VIEW IF NOT EXISTS recent_posts AS SELECT id, score FROM posts;
CREATE MATERIALIZED VIEW post_scores AS SELECT id, score FROM posts;
COMMENT ON VIEW post_scores IS 'Scores by post';
