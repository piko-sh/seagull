-- sgl.query(name: Aliases, command: one)
SELECT 1 AS WHERE$A00, 'x' AS GROUP$X, 2.5 AS LIMIT$Y;

-- sgl.query(name: BareAlias, command: one)
SELECT 1 WHERE$A00;

-- sgl.query(name: Columns, command: many)
SELECT id, WHERE$A00, SELECT$note, FROM$code FROM ledger WHERE WHERE$A00 > $1 ORDER BY WHERE$A00;

-- sgl.query(name: Lines, command: many)
SELECT l.id FROM ORDER$lines AS l;
