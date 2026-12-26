-- sgl.query(name: NullSafeComparison, command: many)
SELECT id FROM berths WHERE taken_by IS NOT DISTINCT FROM {holder:Nullable(String)};

-- sgl.query(name: NullSafeOperator, command: many)
SELECT id FROM berths WHERE taken_by <=> {holder:Nullable(String)};

-- sgl.query(name: InTheSelectList, command: many)
SELECT id, taken_by IS DISTINCT FROM {holder:Nullable(String)} AS changed FROM berths;

-- sgl.query(name: InAJoin, command: many)
SELECT berths.id FROM berths JOIN moorings ON berths.taken_by IS NOT DISTINCT FROM moorings.taken_by;

-- sgl.query(name: MaterialisedOnce, command: many)
WITH d AS MATERIALIZED (SELECT id FROM berths) SELECT id FROM d;

-- sgl.query(name: MaterialisedNamedColumns, command: many)
WITH d (number) AS MATERIALIZED (SELECT id FROM berths) SELECT number FROM d;

-- sgl.query(name: LimitPlusZero, command: many)
SELECT id FROM berths LIMIT {n:UInt64} + 0;

-- sgl.query(name: InAnOrderBy, command: many)
SELECT id FROM berths ORDER BY taken_by IS DISTINCT FROM 'nobody', id;

-- sgl.query(name: ColumnNamedDistinct, command: many)
SELECT id, NOT distinct FROM flags;
