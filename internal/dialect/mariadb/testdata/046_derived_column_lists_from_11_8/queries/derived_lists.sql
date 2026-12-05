-- sgl.query(name: FullDerived, command: many)
SELECT d.x, d.y FROM (SELECT k, v FROM a) AS d (x, y);

-- sgl.query(name: RenamedDerived, command: one)
SELECT x FROM (SELECT k FROM a WHERE k = :k) AS d (x);
