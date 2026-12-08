-- sgl.query(name: DoubledComma, command: exec)
INSERT INTO c VALUES (1,, 'x');

-- sgl.query(name: ShortRow, command: exec)
INSERT INTO c VALUES (1);

-- sgl.query(name: QueryForAnEmptyList, command: exec)
INSERT INTO c () SELECT a.id FROM a;

-- sgl.query(name: TargetAlias, command: exec)
INSERT INTO c AS z VALUES (1, 'x');

-- sgl.query(name: UpdateWithoutAssignments, command: exec)
INSERT INTO c VALUES (1, 'x') ON DUPLICATE KEY UPDATE;

-- sgl.query(name: UpdateWithATrailingWord, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) AS new ON DUPLICATE KEY UPDATE v = new.v garbage;

-- sgl.query(name: RowAliasAfterATableQuery, command: exec)
INSERT INTO c TABLE a AS new ON DUPLICATE KEY UPDATE v = new.v;

-- sgl.query(name: SetAfterAColumnList, command: exec)
INSERT INTO c (id, v) SET;

-- sgl.query(name: AsWithoutAnAlias, command: exec)
INSERT INTO c WITH x AS (SELECT a.id, a.v FROM a) SELECT x.id, x.v FROM x AS;

-- sgl.query(name: RowOfDefaults, command: exec)
INSERT INTO c VALUES ();

-- sgl.query(name: RowAliasAfterValues, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) AS new ON DUPLICATE KEY UPDATE v = new.v;
