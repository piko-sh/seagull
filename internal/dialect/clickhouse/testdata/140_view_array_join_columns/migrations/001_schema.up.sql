CREATE TABLE posts (id UInt64, tags Array(String)) ENGINE = MergeTree ORDER BY id;

CREATE VIEW post_tags AS SELECT id, tag FROM posts ARRAY JOIN tags AS tag;
