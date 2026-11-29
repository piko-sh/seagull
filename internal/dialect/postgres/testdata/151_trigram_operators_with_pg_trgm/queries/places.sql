-- sgl.query(name: Similar, command: many)
SELECT id FROM places WHERE label % $1;

-- sgl.query(name: WordSimilar, command: many)
SELECT id FROM places WHERE label %> $1 OR label %>> $1;

-- sgl.query(name: Nearest, command: many)
SELECT id, label <-> $1 AS distance, label <<-> $1 AS word_distance, label <<<-> $1 AS strict_distance, label % $1 AS matched
FROM places
ORDER BY label <-> $1
LIMIT 5;

-- sgl.query(name: Scores, command: many)
SELECT id, similarity(label, $1) AS score, word_similarity($1, label) AS word_score, show_trgm(label) AS grams FROM places;

-- sgl.query(name: Remainders, command: many)
SELECT id, stock % 7 AS remainder FROM places WHERE stock % 2 = 0;

-- sgl.query(name: OtherDistances, command: many)
SELECT id, query <-> query AS followed, spot <-> point(0, 0) AS distance FROM places;
