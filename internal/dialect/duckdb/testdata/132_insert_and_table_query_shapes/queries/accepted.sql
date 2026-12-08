-- sgl.query(name: InsertTrailingComma, command: exec)
INSERT INTO items (id, name) VALUES (?, ?),;

-- sgl.query(name: InsertWholeRow, command: exec)
INSERT INTO items VALUES (?, ?);

-- sgl.query(name: InsertByName, command: exec)
INSERT INTO items BY NAME SELECT p.id AS id FROM peers AS p;

-- sgl.query(name: InsertTable, command: exec)
INSERT INTO items TABLE items;

-- sgl.query(name: UpsertExpression, command: exec)
INSERT INTO items AS z (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = z.name || excluded.name WHERE excluded.id > 0;

-- sgl.query(name: UpsertUnknownTarget, command: exec)
INSERT INTO items (id, name) VALUES (?, ?) ON CONFLICT (nope) DO NOTHING;

-- sgl.query(name: DeleteReturningKeywordAlias, command: many)
DELETE FROM items WHERE items.id = ? RETURNING id SET;

-- sgl.query(name: TableOrdered, command: many)
TABLE items ORDER BY id LIMIT 1;
