CREATE TABLE posts (id int PRIMARY KEY, score int);
CREATE PROCEDURE reset_scores() LANGUAGE sql AS $$ UPDATE posts SET score = 0 $$;
CREATE FUNCTION top_score() RETURNS int LANGUAGE sql AS $$ SELECT max(score) FROM posts $$;
