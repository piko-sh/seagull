-- sgl.query(name: TableOID, command: many)
SELECT id, tableoid FROM sc;

-- sgl.query(name: Xmin, command: many)
SELECT id, xmin FROM sc;

-- sgl.query(name: Cmin, command: many)
SELECT id, cmin FROM sc;

-- sgl.query(name: Xmax, command: many)
SELECT id, xmax FROM sc;

-- sgl.query(name: Cmax, command: many)
SELECT id, cmax FROM sc;

-- sgl.query(name: Ctid, command: many)
SELECT id FROM sc WHERE ctid IS NOT NULL;
