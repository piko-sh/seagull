-- sgl.query(name: AddBoat, command: exec)
INSERT INTO boats (id, name, harbour_id, home_id) VALUES (?, ?, ?, ?);

-- sgl.query(name: ListBoats, command: many)
SELECT id, name, harbour_id, home_id FROM boats ORDER BY id;

-- sgl.query(name: CatchRollup, command: many)
SELECT region, SUM(weight) AS total, COUNT(*) AS catches
FROM catches
GROUP BY region WITH ROLLUP;
