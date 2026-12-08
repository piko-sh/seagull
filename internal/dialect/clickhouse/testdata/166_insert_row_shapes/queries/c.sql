-- sgl.query(RowsWithoutCommas, exec)
INSERT INTO c VALUES (1, 'x') (2, 'y'),;

-- sgl.query(FormatValuesRows, exec)
INSERT INTO c FORMAT Values (1, 'x'), (2, 'y');

-- sgl.query(QueryOfTheTableWidth, exec)
INSERT INTO c SELECT a.id, a.v FROM a;

-- sgl.query(QuerySettings, exec)
INSERT INTO c (id, v) (SELECT a.id, a.v FROM a) SETTINGS max_threads = 1;

-- sgl.query(ShortRow, exec)
INSERT INTO c VALUES (1);

-- sgl.query(DoubledComma, exec)
INSERT INTO c VALUES (1, 'x'), (2,, 'y');

-- sgl.query(AdjacentValues, exec)
INSERT INTO c (id, v) VALUES (1 'x');

-- sgl.query(FormatValuesDoubledComma, exec)
INSERT INTO c FORMAT Values (1,, 'x');

-- sgl.query(FormatValuesGarbage, exec)
INSERT INTO c FORMAT Values (1, 'x') garbage;

-- sgl.query(FormatWithoutName, exec)
INSERT INTO c FORMAT (1, 'x');

-- sgl.query(EmptySettings, exec)
INSERT INTO c (id, v) (SELECT a.id, a.v FROM a) SETTINGS;

-- sgl.query(TrailingInto, exec)
INSERT INTO TABLE c SELECT a.id, a.v FROM a INTO;

-- sgl.query(NarrowQuery, exec)
INSERT INTO c SELECT 1;
