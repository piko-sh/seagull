CREATE TABLE posts (id int PRIMARY KEY, score int, index int, family text);
CREATE TABLE indexed_posts (id int PRIMARY KEY, score int, INDEX posts_by_score (score));
CREATE TABLE grouped_posts (id int PRIMARY KEY, score int, FAMILY scores (score));
ALTER TABLE posts ALTER PRIMARY KEY USING COLUMNS (score);
ALTER TABLE posts ALTER COLUMN missing SET STATISTICS 100;
ALTER TABLE posts ALTER COLUMN score SET STATISTICS 100;
