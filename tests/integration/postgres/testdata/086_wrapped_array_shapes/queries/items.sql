-- sgl.query(OrderedTags, many)
SELECT id, tags FROM items ORDER BY items.tags, items.id;

-- sgl.query(DistinctTags, many)
SELECT d.tags FROM (SELECT DISTINCT tags FROM items) AS d ORDER BY d.tags;

-- sgl.query(UnionTags, many)
SELECT u.tags FROM (SELECT tags FROM items UNION SELECT other FROM items) AS u ORDER BY u.tags;

-- sgl.query(GroupedTags, many)
SELECT tags, count(*) AS n FROM items GROUP BY tags ORDER BY items.tags;

-- sgl.query(GroupedAlias, many)
-- sgl.column(g, go_type: "[]string")
SELECT DISTINCT tags AS g, count(*) AS n FROM items GROUP BY g ORDER BY g DESC LIMIT 1 OFFSET 1;

-- sgl.query(BrowseGroups, many, dynamic: runtime)
-- sgl.column(g, go_type: "[]string")
SELECT tags AS g, count(*) AS n FROM items GROUP BY g ORDER BY min(id) ASC, g DESC;

-- sgl.query(PickedGroups, many, dynamic: runtime)
-- sgl.column(g, go_type: "[]string")
SELECT DISTINCT tags AS g, count(*) AS n FROM items GROUP BY g ORDER BY g DESC LIMIT 2;

-- sgl.query(BoundGroups, many, dynamic: runtime)
-- sgl.column(g, go_type: "[]string")
SELECT tags AS g, count(*) AS "__seagull_order_1" FROM items
WHERE id >= $1::bigint GROUP BY g ORDER BY min(id + $1::bigint), g DESC;
