-- sgl.query(name: NumberedScores, command: many)
SELECT id, ROW_NUMBER() OVER (ORDER BY points) AS position FROM scores;

-- sgl.query(name: NamedWindowRanks, command: many)
SELECT id, RANK() OVER ranked AS position FROM scores WINDOW ranked AS (PARTITION BY team ORDER BY points);

-- sgl.query(name: NumberWithoutWindow, command: many)
SELECT id, ROW_NUMBER() AS position FROM scores;

-- sgl.query(name: PreviousWithoutWindow, command: many)
SELECT id, LAG(points) AS previous FROM scores;

-- sgl.query(name: LastWithoutWindow, command: many)
SELECT id, LAST_VALUE(points) AS latest FROM scores;
