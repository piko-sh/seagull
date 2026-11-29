-- sgl.query(name: UsedIndex, command: many, dynamic: runtime)
SELECT id, grp, score FROM items USE INDEX (idx_grp);

-- sgl.query(name: ForcedIndex, command: many, dynamic: runtime)
SELECT i.id, i.grp FROM items AS i FORCE INDEX FOR ORDER BY (PRIMARY) ORDER BY i.id;

-- sgl.query(name: IgnoredKey, command: many, dynamic: runtime)
SELECT i.id, i.grp FROM items i IGNORE KEY FOR JOIN (idx_grp) WHERE i.score > 0;

-- sgl.query(name: SelectedPartition, command: many, dynamic: runtime)
SELECT id, grp FROM items PARTITION (p0) LIMIT 10;

-- sgl.query(name: HintedJoin, command: many, dynamic: runtime)
SELECT i.id, j.grp FROM items PARTITION (p0, p1) AS i USE INDEX () JOIN items AS j FORCE INDEX (idx_grp) ON j.grp = i.grp;

-- sgl.query(name: HintedGroups, command: many, dynamic: runtime)
SELECT grp, count(*) AS total FROM items IGNORE INDEX FOR GROUP BY (idx_grp) GROUP BY grp;
