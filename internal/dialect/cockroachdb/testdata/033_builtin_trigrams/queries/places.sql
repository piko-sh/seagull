-- sgl.query(name: Similar, command: many)
SELECT id, similarity(label, $1) AS score, label % $1 AS matched FROM places WHERE label % $1;

-- sgl.query(name: WordSimilar, command: many)
SELECT id FROM places WHERE label %> $1;

-- sgl.query(name: Nearest, command: many)
SELECT id FROM places ORDER BY label <-> $1 LIMIT 5;

-- sgl.query(name: WordScores, command: many)
SELECT id, word_similarity($1, label) AS word_score FROM places;

-- sgl.query(name: Remainders, command: many)
SELECT id, stock % 7 AS remainder FROM places;
