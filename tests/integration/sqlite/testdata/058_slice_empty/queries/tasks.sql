-- sgl.query(name: FetchByIDs, command: many)
-- ?1 as sgl.param(ids, kind: slice)
SELECT id, status
FROM tasks
WHERE id IN (?1)
ORDER BY id ASC;

-- sgl.query(name: CountByIDs, command: one)
-- ?1 as sgl.param(ids, kind: slice)
SELECT COUNT(*) AS total
FROM tasks
WHERE id IN (?1);

-- sgl.query(name: InThenNotIn, command: many)
-- ?1 as sgl.param(ids, kind: slice)
SELECT id FROM tasks WHERE id IN (?1) AND id NOT IN (?1);

-- sgl.query(name: NotInThenIn, command: many)
-- ?1 as sgl.param(ids, kind: slice)
SELECT id FROM tasks WHERE id NOT IN (?1) AND id IN (?1);
