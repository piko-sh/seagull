-- sgl.query(NestedRight, many)
SELECT a.x, b.y, c.z FROM a LEFT JOIN (b RIGHT JOIN c ON c.b_id = b.id) ON b.a_id = a.id ORDER BY a.x, c.z;

-- sgl.query(NestedFull, many)
SELECT a.x, b.y, c.z FROM a LEFT JOIN (b FULL JOIN c ON c.b_id = b.id) ON b.a_id = a.id ORDER BY a.x, b.y, c.z;

-- sgl.query(NestedDerived, many)
SELECT a.x, d.y FROM a LEFT JOIN (b JOIN (SELECT id, y FROM b) d ON d.id = b.id) ON b.a_id = a.id ORDER BY a.x;

-- sgl.query(CountOffset, one)
SELECT (SELECT count(*) FROM c OFFSET 5) AS n;

-- sgl.query(CountLimitZero, one)
SELECT (SELECT count(*) FROM c LIMIT 0) AS n;

-- sgl.query(CountFetchZero, one)
SELECT (SELECT count(*) FROM c FETCH FIRST 0 ROWS ONLY) AS n;

-- sgl.query(CountPlain, one)
SELECT (SELECT count(*) FROM c) AS n;

-- sgl.query(CountKept, one)
SELECT (SELECT count(*) FROM c WHERE z < 0 LIMIT 1 OFFSET 0) AS n;

-- sgl.query(WindowCounts, many)
SELECT min(x) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND CURRENT ROW) AS least_x,
       max(x) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND 1 PRECEDING) AS previous_x,
       min(x) FILTER (WHERE x < 0) OVER () AS filtered_x
FROM a ORDER BY id;

-- sgl.query(LateralCounts, many)
SELECT a.id, direct.n AS direct_n, conditional.n AS conditional_n
FROM a
LEFT JOIN LATERAL (SELECT count(*) AS n FROM b WHERE b.a_id = a.id) direct ON true
LEFT JOIN LATERAL (SELECT count(*) AS n FROM b WHERE b.a_id = a.id) conditional ON a.id = 1
ORDER BY a.id;
