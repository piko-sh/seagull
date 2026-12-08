-- sgl.query(name: ShortRow, command: exec)
INSERT INTO items VALUES (?);

-- sgl.query(name: ListedShortRow, command: exec)
INSERT INTO items (id, name) VALUES (?, ?), (?);

-- sgl.query(name: EmptyValue, command: exec)
INSERT INTO items (id, name) VALUES (1,, 'x');

-- sgl.query(name: EmptyRow, command: exec)
INSERT INTO items VALUES ();

-- sgl.query(name: AdjacentLiterals, command: exec)
INSERT INTO items VALUES (1 'x');

-- sgl.query(name: NarrowQuery, command: exec)
INSERT INTO items SELECT 1;

-- sgl.query(name: RowWithoutValues, command: exec)
INSERT INTO items (id, name) (?, ?);

-- sgl.query(name: ListedDefaultValues, command: exec)
INSERT INTO items (id, name) DEFAULT VALUES;

-- sgl.query(name: UpsertSubquery, command: exec)
INSERT INTO items (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name WHERE excluded.id IN (SELECT p.id FROM peers AS p);

-- sgl.query(name: UpsertTrailingWord, command: exec)
INSERT INTO items (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name garbage;

-- sgl.query(name: UpsertOpenParenthesis, command: exec)
INSERT INTO items (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name (;

-- sgl.query(name: TableAlias, command: many)
TABLE items z;

-- sgl.query(name: TableWhere, command: many)
TABLE items WHERE items.id = ?;

-- sgl.query(name: InsertTableAlias, command: exec)
INSERT INTO items TABLE items garbage;

-- sgl.query(name: UpsertAliasedColumn, command: exec)
INSERT INTO items AS z (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET AS z name = z.name || excluded.name;

-- sgl.query(name: UpsertMissingColumn, command: exec)
INSERT INTO items AS z (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET = z.name || excluded.name;

-- sgl.query(name: UpsertTwoWordColumn, command: exec)
INSERT INTO items AS z (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET z name = z.name || excluded.name;
