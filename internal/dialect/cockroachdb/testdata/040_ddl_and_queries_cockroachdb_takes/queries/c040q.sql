-- sgl.query(name: RecentPosts, command: many)
SELECT id FROM recent_posts;

-- sgl.query(name: PostsByScore, command: many)
SELECT id, score FROM posts@posts_by_score WHERE score > $1;

-- sgl.query(name: PostsByForcedIndex, command: many)
SELECT p.id FROM posts@{FORCE_INDEX=posts_by_score,ASC} AS p;

-- sgl.query(name: PostsByPrimaryIndex, command: many)
SELECT id FROM posts@posts_pkey;

-- sgl.query(name: PostsByMissingIndex, command: many)
SELECT id FROM posts@posts_by_title;

-- sgl.query(name: ScoreStatistics, command: one)
SELECT corr(score, weight) AS correlation, regr_count(score, ratio) AS pairs, regr_slope(weight, weight) AS slope FROM posts;

-- sgl.query(name: Rounding, command: many)
SELECT ceil(score) AS ceiling, round(ratio, 2) AS rounded, sin(1) AS sine, sqrt(weight) AS root FROM posts;

-- sgl.query(name: Matches, command: many)
SELECT a.id, levenshtein(a.surname, 'smith') AS distance, levenshtein_less_equal(a.surname, 'smith', 2) AS bounded, dmetaphone(a.surname) AS code, daitch_mokotoff(a.surname) AS codes FROM authors AS a;
