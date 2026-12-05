-- sgl.query(name: InnerUsingNullableKey, command: many)
SELECT berth FROM crews JOIN boats USING (berth);

-- sgl.query(name: LeftUsingNullableKey, command: many)
SELECT berth FROM crews LEFT JOIN boats USING (berth);

-- sgl.query(name: FullUsingKey, command: many)
SELECT id FROM crews FULL JOIN boats USING (id);

-- sgl.query(name: FullUsingNullableKey, command: many)
SELECT berth FROM crews FULL JOIN boats USING (berth);

-- sgl.query(name: ShiftedWithDefault, command: many)
SELECT lag(size, 1, 0) OVER (ORDER BY id) AS previous_size, lead(size, 1, 0) OVER (ORDER BY id) AS next_size FROM crews;

-- sgl.query(name: ShiftedWithoutDefault, command: many)
SELECT lag(size) OVER (ORDER BY id) AS previous_size, lag(size, 1, berth) OVER (ORDER BY id) AS defaulted_to_berth FROM crews;

-- sgl.query(name: InnerUsingThenRightJoin, command: many)
SELECT berth FROM crews JOIN boats USING (berth) RIGHT JOIN (SELECT 1 AS one) AS o ON true;

-- sgl.query(name: CountPagination, command: one)
SELECT (SELECT count(*) FROM crews WHERE size < 0 LIMIT 1) AS kept,
       (SELECT count(*) FROM crews LIMIT 3 OFFSET 0) AS still_kept,
       (SELECT count(*) FROM crews LIMIT 0) AS empty_limit,
       (SELECT count(*) FROM crews LIMIT 1 OFFSET 1) AS skipped,
       (SELECT count(*) FROM crews WHERE size < 0 GROUP BY size LIMIT 1) AS grouped,
       (SELECT count(*) FROM crews HAVING count(*) < 0 LIMIT 1) AS rejected;

-- sgl.query(name: AggregateFrames, command: many)
SELECT min(size) OVER () AS smallest,
       max(size) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND CURRENT ROW) AS largest,
       avg(size) OVER (ORDER BY id RANGE BETWEEN CURRENT ROW AND UNBOUNDED FOLLOWING) AS mean_size,
       min(berth) OVER () AS nullable_input,
       max(size) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND 1 PRECEDING) AS before_row,
       min(size) OVER (ORDER BY id ROWS BETWEEN 1 FOLLOWING AND 2 FOLLOWING) AS after_row
FROM crews;

-- sgl.query(name: FrameExclusions, command: many)
SELECT min(size) OVER (ORDER BY id ROWS CURRENT ROW EXCLUDE CURRENT ROW) AS excluded,
       max(size) OVER (ORDER BY id GROUPS CURRENT ROW EXCLUDE GROUP) AS excluded_group,
       min(size) OVER (ORDER BY id RANGE CURRENT ROW EXCLUDE TIES) AS kept_tie,
       min(size) FILTER (WHERE size < 0) OVER () AS filtered
FROM crews;

-- sgl.query(name: LateralCounts, command: many)
SELECT b.id, a.n AS always_matches, a.largest, conditional.n AS conditional_count,
       clipped.n AS clipped_count, grouped.n AS grouped_count, rejected.n AS rejected_count
FROM boats AS b
LEFT JOIN LATERAL (SELECT count(*) AS n, max(size) AS largest FROM crews WHERE crews.id = b.id LIMIT 1) AS a ON true
LEFT JOIN LATERAL (SELECT count(*) AS n FROM crews) AS conditional ON b.length > 0
LEFT JOIN LATERAL (SELECT count(*) AS n FROM crews LIMIT 0) AS clipped ON true
LEFT JOIN LATERAL (SELECT count(*) AS n FROM crews WHERE crews.id = b.id GROUP BY size) AS grouped ON true
LEFT JOIN LATERAL (SELECT count(*) AS n FROM crews HAVING count(*) < 0) AS rejected ON true;

-- sgl.query(name: NamedFrames, command: many)
SELECT min(size) OVER kept AS named_min, max(size) OVER skipped AS named_max
FROM crews
WINDOW kept AS (ORDER BY id ROWS CURRENT ROW),
       skipped AS (ORDER BY id ROWS BETWEEN 1 PRECEDING AND 1 PRECEDING);

-- sgl.query(name: OtherRowBounds, command: one)
SELECT (SELECT count(*) FROM crews LIMIT 1 - 1) AS computed_limit,
       (SELECT count(*) FROM crews LIMIT $1) AS unknown_limit,
       (SELECT count(*) FROM crews OFFSET 0) AS kept_offset,
       (SELECT count(*) FROM crews ORDER BY generate_series(1, 0) LIMIT 1) AS empty_order_set;

-- sgl.query(name: LateralThenRight, command: many)
SELECT d.n FROM crews AS c LEFT JOIN LATERAL (SELECT count(*) AS n FROM boats) AS d ON true
RIGHT JOIN boats AS b ON false;

-- sgl.query(name: EnclosedLateral, command: many)
SELECT d.n FROM boats AS b LEFT JOIN (crews AS c LEFT JOIN LATERAL (SELECT count(*) AS n FROM boats) AS d ON true) ON false;
