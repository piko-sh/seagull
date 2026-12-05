-- sgl.query(Counter, many)
WITH RECURSIVE r AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r;

-- sgl.query(Int32Counter, many)
WITH RECURSIVE r AS (SELECT toInt32(1) AS n UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r;

-- sgl.query(Doubling, many)
WITH RECURSIVE r AS (SELECT 1 AS n, 'a' AS s UNION ALL SELECT n * 2, s FROM r WHERE n < 3) SELECT n, s FROM r;

-- sgl.query(CastCounter, many)
WITH RECURSIVE r AS (SELECT 1 AS n UNION ALL SELECT toUInt8(n + 1) FROM r WHERE n < 3) SELECT n FROM r;

-- sgl.query(FloatCounter, many)
WITH RECURSIVE r AS (SELECT 1.5 AS n UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r;

-- sgl.query(Countdown, many)
WITH RECURSIVE r AS (SELECT 1 AS n UNION ALL SELECT n - 1 FROM r WHERE n > -3) SELECT n FROM r;

-- sgl.query(NullableCounter, many)
WITH RECURSIVE r AS (SELECT CAST(NULL AS Nullable(UInt8)) AS n UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r;
