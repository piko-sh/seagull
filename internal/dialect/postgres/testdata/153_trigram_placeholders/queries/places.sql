-- sgl.query(name: WordSimilarBefore, command: many)
SELECT id FROM places WHERE $1 <% label;

-- sgl.query(name: WordSimilarAfter, command: many)
SELECT id FROM places WHERE label %> $1;

-- sgl.query(name: SimilarBefore, command: many)
SELECT id FROM places WHERE $1 % label;

-- sgl.query(name: StrictBefore, command: many)
SELECT id FROM places WHERE $1 <<% places.label OR label %>> $2;

-- sgl.query(name: DistanceBefore, command: many)
SELECT id, $1 <-> label AS distance, $1 <<-> label AS word_distance FROM places;

-- sgl.query(name: VarcharBefore, command: many)
SELECT id FROM places WHERE $1 <% code;

-- sgl.query(name: BitsBefore, command: many)
SELECT id FROM places WHERE $1 & id = 0;
