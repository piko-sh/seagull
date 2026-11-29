CREATE TABLE posts (id int PRIMARY KEY, score int, CONSTRAINT score_positive CHECK (score > 0), CONSTRAINT score_small CHECK (score < 1000));
CREATE TABLE archive (id int PRIMARY KEY);
ALTER TABLE posts RENAME CONSTRAINT score_positive TO score_small;
ALTER TABLE posts RENAME CONSTRAINT score_positive TO score_positive;
ALTER TABLE posts RENAME CONSTRAINT posts_pkey TO archive;
