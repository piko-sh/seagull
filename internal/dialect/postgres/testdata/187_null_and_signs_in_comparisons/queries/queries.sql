-- sgl.query(name: ComparedWith, command: many)
SELECT id FROM berths WHERE taken_by = $1;

-- sgl.query(name: ReversedComparison, command: many)
SELECT id FROM berths WHERE $1 > taken_by;

-- sgl.query(name: BetweenTwo, command: many)
SELECT id FROM berths WHERE taken_by BETWEEN $1 AND $2;

-- sgl.query(name: InTwo, command: many)
SELECT id FROM berths WHERE taken_by IN ($1, $2);

-- sgl.query(name: NullSafeComparison, command: many)
SELECT id FROM berths WHERE taken_by IS NOT DISTINCT FROM $1;

-- sgl.query(name: NullSafeWithRequiredColumn, command: many)
SELECT id FROM berths WHERE depth IS NOT DISTINCT FROM $1;

-- sgl.query(name: LaterArmOfADerivedTable, command: many)
SELECT d.id FROM (SELECT b.id FROM berths AS b UNION ALL SELECT m.id FROM moorings AS m WHERE m.taken_by = $1) AS d;

-- sgl.query(name: LaterArmOfACTE, command: many)
WITH d AS (SELECT b.id FROM berths AS b UNION ALL SELECT m.id FROM moorings AS m WHERE m.taken_by = $1) SELECT id FROM d;

-- sgl.query(name: TestedForNull, command: many)
SELECT id FROM berths WHERE $1::text IS NULL OR taken_by = $1;

-- sgl.query(name: MaterialisedOnce, command: many)
WITH d AS MATERIALIZED (SELECT id FROM berths) SELECT id FROM d;

-- sgl.query(name: NotMaterialised, command: many)
WITH d AS NOT MATERIALIZED (SELECT id FROM berths) SELECT id FROM d;

-- sgl.query(name: SignedLimit, command: many)
SELECT id FROM berths LIMIT +$1::bigint;

-- sgl.query(name: LimitPlusZero, command: many)
SELECT id FROM berths LIMIT $1 + 0;

-- sgl.query(name: ComparedInASubquery, command: many)
SELECT id FROM berths WHERE taken_by = $1 AND id IN (SELECT m.id FROM moorings AS m WHERE m.taken_by = $2);

-- sgl.query(name: GivenADefault, command: many)
SELECT id FROM berths WHERE taken_by = COALESCE($1, 'nobody');

-- sgl.query(name: RowComparison, command: many)
SELECT id FROM berths WHERE (id, taken_by) = ($1, $2);

-- sgl.query(name: InACase, command: many)
SELECT id, CASE WHEN taken_by = $1 THEN 1 ELSE 0 END AS theirs FROM berths;

-- sgl.query(name: SignAfterAKeyword, command: many)
SELECT id FROM berths WHERE -$1::bigint < depth AND depth BETWEEN -$2::bigint AND +$3::bigint;

-- sgl.query(name: ComparedAndNullSafeInASubquery, command: many)
SELECT id FROM berths WHERE taken_by = $1 AND id IN (SELECT m.id FROM moorings AS m WHERE m.taken_by IS NOT DISTINCT FROM $1);

-- sgl.query(name: KeywordNamedColumn, command: many)
SELECT id FROM shifts WHERE next - $1 > 3;

-- sgl.query(name: NegatedComparison, command: many)
SELECT id FROM berths WHERE depth > -$1::bigint;
