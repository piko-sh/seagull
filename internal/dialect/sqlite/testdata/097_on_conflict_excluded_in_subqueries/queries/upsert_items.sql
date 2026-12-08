-- sgl.query(name: UpsertItem, command: exec)
INSERT INTO items (id, name, code) VALUES (?1, ?2, ?3)
ON CONFLICT (id) DO UPDATE SET
    code = CASE WHEN EXISTS (SELECT 1 FROM blocked AS b
                             WHERE b.code = excluded.code AND b.item_id = items.id)
                THEN items.code ELSE excluded.code END,
    name = (SELECT excluded.name);

-- sgl.query(name: UpsertMisspelt, command: exec)
INSERT INTO items (id, name, code) VALUES (?1, ?2, ?3)
ON CONFLICT (id) DO UPDATE SET
    name = (SELECT b.code FROM blocked AS b WHERE b.code = excluded.nope);

-- sgl.query(name: InsertWithoutConflict, command: exec)
INSERT INTO items (id, name)
SELECT b.item_id, b.code FROM blocked AS b WHERE b.code = excluded.code;
