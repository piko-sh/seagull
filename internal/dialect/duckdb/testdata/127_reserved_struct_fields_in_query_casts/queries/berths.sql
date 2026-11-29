-- sgl.query(name: SelectCast, command: many)
SELECT {'at': 1}::STRUCT(at INTEGER) AS spot FROM berths;

-- sgl.query(name: InsertCast, command: exec)
INSERT INTO berths VALUES (1, {'a': 1}::STRUCT(a INTEGER, "order" INTEGER)::STRUCT(at INTEGER));

-- sgl.query(name: InsertCastFunction, command: exec)
INSERT INTO berths VALUES (2, CAST({'a': 1} AS STRUCT(a STRUCT(select INTEGER))));

-- sgl.query(name: UpdateCast, command: exec)
UPDATE berths SET spot = {'a': 1}::UNION(at INTEGER, b VARCHAR);

-- sgl.query(name: QuotedFields, command: exec)
UPDATE berths SET spot = {'a': 1}::STRUCT("at" INTEGER, a INTEGER);
