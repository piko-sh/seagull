-- sgl.query(name: InsertOrSkip, command: exec)
INSERT INTO items (id, name) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING;

-- sgl.query(name: InsertOrSkipMisspelt, command: exec)
INSERT INTO items (id, name) VALUES ($1, $2) ON CONFLICT (nope) DO NOTHING;

-- sgl.query(name: InsertAliasedOrUpdate, command: exec)
INSERT INTO items AS i (id, name) VALUES ($1, $2) ON CONFLICT (id, nope) DO UPDATE SET name = excluded.name;

-- sgl.query(name: InsertOrSkipByExpression, command: exec)
INSERT INTO items (id, name) VALUES ($1, $2) ON CONFLICT (lower(name)) DO NOTHING;
