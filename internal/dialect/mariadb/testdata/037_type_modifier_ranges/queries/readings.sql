-- sgl.query(name: ReadingAsDecimal, command: one)
SELECT CAST(fine AS DECIMAL(65, 31)) AS rounded FROM readings WHERE id = ?;

-- sgl.query(name: ReadingAsFloat, command: one)
SELECT CAST(fine AS FLOAT) AS approximate FROM readings WHERE id = ?;

-- sgl.query(name: ReadingAsSizedFloat, command: one)
SELECT CAST(fine AS FLOAT(30)) AS approximate FROM readings WHERE id = ?;
