-- sgl.query(name: UseExisting, command: many)
SELECT id FROM keyed USE INDEX (b, b_2, c, fk_named) FORCE INDEX FOR ORDER BY (PRIMARY) IGNORE KEY (a, uq_named, IDX_LATER)
ORDER BY id;

-- sgl.query(name: UseMissing, command: many)
SELECT id FROM keyed USE INDEX (missing_index);

-- sgl.query(name: ForeignKeyName, command: many)
SELECT id FROM keyed IGNORE INDEX (keyed_ibfk_1);

-- sgl.query(name: ViewHint, command: many)
SELECT id FROM keyed_view USE INDEX (b);

-- sgl.query(name: UpdateMissing, command: exec)
UPDATE keyed FORCE INDEX (missing_index) SET b = 1 WHERE id = 1;

-- sgl.query(name: DeleteHinted, command: exec)
DELETE FROM keyed USE INDEX (b) WHERE id = 1;

-- sgl.query(name: DeleteMissing, command: exec)
DELETE FROM keyed AS k IGNORE INDEX (missing_index) WHERE k.id = 1;

-- sgl.query(name: CommonTableHint, command: many)
WITH recent AS (SELECT id FROM keyed) SELECT id FROM recent USE INDEX (PRIMARY);
