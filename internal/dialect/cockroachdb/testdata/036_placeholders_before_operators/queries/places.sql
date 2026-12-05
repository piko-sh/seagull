-- sgl.query(name: SimilarBefore, command: many)
SELECT id FROM places WHERE $1 % label;

-- sgl.query(name: BitsBefore, command: many)
SELECT id FROM places WHERE $1 & flags = 0;
