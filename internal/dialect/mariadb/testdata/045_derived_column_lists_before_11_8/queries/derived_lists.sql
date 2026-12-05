-- sgl.query(name: AliasedInSelect, command: many)
SELECT d.x, d.y FROM (SELECT k AS x, v AS y FROM a) AS d;

-- sgl.query(name: FullDerived, command: many)
SELECT d.x, d.y FROM (SELECT k, v FROM a) AS d (x, y);
