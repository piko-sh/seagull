-- sgl.query(name: GroupChildren, command: many, group_by: parents.id)
-- sgl.embed(parents, from: p)
-- sgl.embed(children, from: c)
SELECT p.id, c.id, c.value
FROM parents AS p LEFT JOIN children AS c ON c.parent = p.id
ORDER BY p.id, c.id;
