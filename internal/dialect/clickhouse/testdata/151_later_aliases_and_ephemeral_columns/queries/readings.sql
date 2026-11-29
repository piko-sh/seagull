-- sgl.query(LaterAlias, many)
SELECT y + 1 AS z, id * 2 AS y FROM readings;

-- sgl.query(LaterAliasShadowsColumn, many)
SELECT x + 1 AS next, id AS x FROM readings;

-- sgl.query(ChainOfLaterAliases, many)
SELECT b + 1 AS a, toString(id) AS c, length(c) AS b FROM readings;

-- sgl.query(StarLeavesOutEphemeral, many)
SELECT * FROM readings;

-- sgl.query(InsertEphemeral, exec)
INSERT INTO readings (id, x, raw) VALUES ({id:Int64}, {x:String}, {raw:Int64});
