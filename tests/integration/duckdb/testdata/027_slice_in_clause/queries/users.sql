-- sgl.query(name: GetUsersByIDs, command: many)
-- $1 as sgl.param(ids, kind: slice)
SELECT id, name FROM users WHERE id IN ($1) ORDER BY id;

-- sgl.query(name: InThenNotIn, command: many)
-- $1 as sgl.param(ids, kind: slice)
SELECT id FROM users WHERE id IN ($1) AND id NOT IN ($1);

-- sgl.query(name: NotInThenIn, command: many)
-- $1 as sgl.param(ids, kind: slice)
SELECT id FROM users WHERE id NOT IN ($1) AND id IN ($1);
