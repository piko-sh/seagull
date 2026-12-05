-- sgl.query(name: IndexedItems, command: many, dynamic: runtime)
SELECT id, grp, score FROM items INDEXED BY idx_grp;

-- sgl.query(name: AliasedIndexed, command: many, dynamic: runtime)
SELECT i.id, i.grp FROM items AS i INDEXED BY idx_grp ORDER BY i.id;

-- sgl.query(name: NotIndexed, command: many, dynamic: runtime)
SELECT i.id, i.grp FROM items i NOT INDEXED WHERE i.score > 0;

-- sgl.query(name: IndexedJoin, command: many, dynamic: runtime)
SELECT i.id, j.grp FROM items AS i NOT INDEXED JOIN items AS j INDEXED BY idx_grp ON j.grp = i.grp;

-- sgl.query(name: IndexedGroups, command: many, dynamic: runtime)
SELECT grp, count(*) AS total FROM items INDEXED BY idx_grp GROUP BY grp;
