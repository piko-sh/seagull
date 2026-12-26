-- sgl.query(UpsertSteps, batch, complete: true)
INSERT INTO steps (id, name, created_at, updated_at) VALUES (?1, ?2, ?3, ?4)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, updated_at = excluded.updated_at;

-- sgl.query(StampSteps, batch)
-- ?1 as sgl.param(id)
-- ?2 as sgl.param(name)
-- ?3 as sgl.param(at)
INSERT INTO steps (id, name, created_at, updated_at) VALUES (?1, ?2, ?3, ?3)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, updated_at = excluded.updated_at;

-- sgl.query(AddSteps, batch, complete: true)
INSERT INTO steps (id, name, created_at, updated_at) VALUES (?1, ?2, ?3, ?4) ON CONFLICT (id) DO NOTHING;

-- sgl.query(CopySteps, batch)
INSERT INTO steps (id, name, created_at, updated_at)
VALUES (?1, ?2, ?3, (SELECT count(*) FROM steps)) ON CONFLICT (id) DO NOTHING;

-- sgl.query(FindSteps, many)
-- ?1 as sgl.param(names, kind: slice)
-- ?2 as sgl.param(ids, kind: slice)
-- ?3 as sgl.param(after)
SELECT id, name FROM steps
WHERE id IN (?2) AND name IN (?1) AND created_at > ?3 AND id IN (?2)
ORDER BY id;

-- sgl.query(ListSteps, many)
SELECT id, name, created_at, updated_at FROM steps ORDER BY id;
