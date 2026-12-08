-- sgl.query(name: UpsertItem, command: exec)
INSERT INTO items (id, name, code) VALUES (?, ?, ?) AS new
ON DUPLICATE KEY UPDATE
    code = CASE WHEN EXISTS (SELECT 1 FROM blocked AS b
                             WHERE b.code = new.code AND b.item_id = items.id)
                THEN items.code ELSE new.code END,
    name = (SELECT new.name);

-- sgl.query(name: UpsertRenamed, command: exec)
INSERT INTO items (id, name, code) VALUES (?, ?, ?) AS new(i, n, c)
ON DUPLICATE KEY UPDATE
    code = (SELECT b.code FROM blocked AS b WHERE b.code = new.c LIMIT 1);

-- sgl.query(name: UpsertRenamedOldName, command: exec)
INSERT INTO items (id, name, code) VALUES (?, ?, ?) AS new(i, n, c)
ON DUPLICATE KEY UPDATE
    code = (SELECT b.code FROM blocked AS b WHERE b.code = new.code LIMIT 1);
