-- sgl.query(name: DoubledComma, command: exec)
INSERT INTO c (id, v) VALUES (?,, ?) RETURNING id, v;

-- sgl.query(name: ShortRow, command: exec)
INSERT INTO c () VALUES (1);

-- sgl.query(name: NarrowQuery, command: exec)
INSERT INTO c SELECT 1;

-- sgl.query(name: TargetAlias, command: exec)
INSERT INTO c AS z (id, v) VALUES (?, ?) RETURNING id, v;

-- sgl.query(name: UpdateWithoutAssignments, command: exec)
INSERT INTO c VALUES (1, 'x') ON DUPLICATE KEY UPDATE;

-- sgl.query(name: UpdateWithATrailingWord, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON DUPLICATE KEY UPDATE v = VALUES(v) garbage;

-- sgl.query(name: SetWithoutAssignments, command: exec)
INSERT INTO c SET;

-- sgl.query(name: RowOfDefaults, command: exec)
INSERT INTO c () VALUES ();

-- sgl.query(name: UpdateFromTheInsertedValues, command: exec)
INSERT INTO c (id, v) VALUES (?, ?) ON DUPLICATE KEY UPDATE v = VALUES(v);
