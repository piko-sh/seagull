-- sgl.query(name: ComparedWith, command: many)
SELECT id FROM berths WHERE taken_by = ?;

-- sgl.query(name: ReversedComparison, command: many)
SELECT id FROM berths WHERE ? > taken_by;

-- sgl.query(name: BetweenTwo, command: many)
SELECT id FROM berths WHERE taken_by BETWEEN ? AND ?;

-- sgl.query(name: InTwo, command: many)
SELECT id FROM berths WHERE taken_by IN (?, ?);

-- sgl.query(name: NullSafeComparison, command: many)
SELECT id FROM berths WHERE taken_by <=> ?;

-- sgl.query(name: NullSafeWithRequiredColumn, command: many)
SELECT id FROM berths WHERE depth <=> ?;

-- sgl.query(name: LaterArmOfADerivedTable, command: many)
SELECT d.id FROM (SELECT b.id FROM berths AS b UNION ALL SELECT m.id FROM moorings AS m WHERE m.taken_by = ?) AS d;

-- sgl.query(name: LaterArmOfACTE, command: many)
WITH d AS (SELECT b.id FROM berths AS b UNION ALL SELECT m.id FROM moorings AS m WHERE m.taken_by = ?) SELECT id FROM d;

-- sgl.query(name: ComparedInASubquery, command: many)
SELECT id FROM berths WHERE taken_by = ? AND id IN (SELECT m.id FROM moorings AS m WHERE m.taken_by = ?);

-- sgl.query(name: GivenADefault, command: many)
SELECT id FROM berths WHERE taken_by = COALESCE(?, 'nobody');

-- sgl.query(name: RowComparison, command: many)
SELECT id FROM berths WHERE (id, taken_by) = (?, ?);

-- sgl.query(name: InACase, command: many)
SELECT id, CASE WHEN taken_by = ? THEN 1 ELSE 0 END AS theirs FROM berths;

-- sgl.query(name: SignAfterAKeyword, command: many)
SELECT id FROM berths WHERE -? < depth AND depth BETWEEN -? AND +?;

-- sgl.query(name: NegatedComparison, command: many)
SELECT id FROM berths WHERE depth > -?;
