-- sgl.query(name: BumpInDerivedTable, command: many, dynamic: runtime)
SELECT id FROM (SELECT id, bump_score() AS bumped FROM items) AS changed

-- sgl.query(name: BumpInCTE, command: many, dynamic: runtime)
WITH changed AS (SELECT id, bump_score() AS bumped FROM items) SELECT id FROM changed

-- sgl.query(name: ReadInDerivedTable, command: many, dynamic: runtime)
SELECT id FROM (SELECT id, read_score() AS top FROM items) AS read
