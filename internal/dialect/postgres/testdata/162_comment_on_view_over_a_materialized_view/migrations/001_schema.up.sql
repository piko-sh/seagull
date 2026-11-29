CREATE TABLE posts (id int PRIMARY KEY, score int);
CREATE MATERIALIZED VIEW post_scores AS SELECT id, score FROM posts;
CREATE VIEW recent_posts AS SELECT id FROM posts;
COMMENT ON MATERIALIZED VIEW post_scores IS 'Scores by post';
COMMENT ON VIEW recent_posts IS 'Recent posts';
COMMENT ON VIEW post_scores IS 'Scores by post';
