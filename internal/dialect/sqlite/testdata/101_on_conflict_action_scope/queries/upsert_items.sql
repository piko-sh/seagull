-- sgl.query(name: UpsertAliased, command: exec)
INSERT INTO items AS i (id, name) VALUES (?1, ?2)
ON CONFLICT (id) DO UPDATE SET name = i.name || excluded.name WHERE i.code IS NULL;

-- sgl.query(name: UpsertUnaliased, command: exec)
INSERT INTO items (id, name) VALUES (?1, ?2)
ON CONFLICT (id) DO UPDATE SET name = items.name || excluded.name WHERE items.code IS NULL;

-- sgl.query(name: UpsertByHiddenName, command: exec)
INSERT INTO items AS i (id, name) VALUES (?1, ?2)
ON CONFLICT (id) DO UPDATE SET name = items.name;

-- sgl.query(name: UpsertByUndeclaredAlias, command: exec)
INSERT INTO items (id, name) VALUES (?1, ?2)
ON CONFLICT (id) DO UPDATE SET name = i.name || excluded.name;

-- sgl.query(name: UpsertMisspeltExcluded, command: exec)
INSERT INTO items (id, name) VALUES (?1, ?2)
ON CONFLICT (id) DO UPDATE SET name = excluded.nope;
