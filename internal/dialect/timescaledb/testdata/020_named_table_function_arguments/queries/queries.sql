-- sgl.query(name: ByArrow, command: many)
SELECT id FROM latest($1, most => $2);

-- sgl.query(name: ByColonEquals, command: many)
SELECT id FROM latest(most := $1, since := $2);
