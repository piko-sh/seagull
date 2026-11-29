-- sgl.query(name: UseExisting, command: many)
SELECT id FROM keyed USE INDEX (b, b_2, c, fk_named) FORCE INDEX FOR ORDER BY (PRIMARY) IGNORE KEY (a, uq_named, IDX_LATER)
ORDER BY id;

-- sgl.query(name: UseNone, command: many)
SELECT id FROM keyed USE INDEX ();

-- sgl.query(name: UseMissing, command: many)
SELECT id FROM keyed USE INDEX (missing_index);

-- sgl.query(name: ForceMissing, command: many)
SELECT k.id FROM keyed AS k FORCE INDEX (b, missing_index) JOIN parents p IGNORE INDEX FOR JOIN (absent) ON p.id = k.c;

-- sgl.query(name: ForeignKeyName, command: many)
SELECT id FROM keyed IGNORE INDEX (keyed_ibfk_1);

-- sgl.query(name: ViewHint, command: many)
SELECT id FROM keyed_view USE INDEX (b);

-- sgl.query(name: CommonTableHint, command: many)
WITH recent AS (SELECT id FROM keyed) SELECT id FROM recent USE INDEX (anything);

-- sgl.query(name: UpdateMissing, command: exec)
UPDATE keyed USE INDEX (missing_index) SET b = 1 WHERE id = 1;

-- sgl.query(name: NestedMissing, command: many)
SELECT id FROM parents WHERE id IN (SELECT c FROM keyed FORCE INDEX (absent_index));
