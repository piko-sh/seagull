-- sgl.query(name: AddBerth, command: exec)
INSERT INTO berths (id, harbour_id) VALUES (?, ?);

-- sgl.query(name: ListBerths, command: many)
SELECT b.id, h.name AS harbour
FROM berths b
JOIN harbours h ON h.id = b.harbour_id
ORDER BY b.id;
