-- sgl.query(name: RepeatByBigint, command: many)
SELECT repeat(label, id) AS banner FROM labels;

-- sgl.query(name: LeftByBigint, command: many)
SELECT left(label, id) AS prefix FROM labels;

-- sgl.query(name: RoundToBigintPlaces, command: many)
SELECT round(price, id) AS rounded FROM labels;

-- sgl.query(name: LagByBigint, command: many)
SELECT lag(label, id) OVER (ORDER BY id) AS previous FROM labels;

-- sgl.query(name: RepeatByCount, command: many)
SELECT repeat(label, count(*)) AS banner FROM labels GROUP BY label;

-- sgl.query(name: RepeatByInteger, command: many)
SELECT repeat(label, width) AS banner FROM labels;

-- sgl.query(name: RepeatBySmallint, command: many)
SELECT repeat(label, small) AS banner FROM labels;

-- sgl.query(name: RepeatByLiteral, command: many)
SELECT repeat(label, 3) AS banner FROM labels;

-- sgl.query(name: RepeatByCastBigint, command: many)
SELECT repeat(label, id::int) AS banner FROM labels;

-- sgl.query(name: RepeatByParameter, command: many)
SELECT repeat(label, $1) AS banner FROM labels;

-- sgl.query(name: SetBitAtBigint, command: many)
SELECT set_bit('\x00'::bytea, id, 1) AS flagged FROM labels;

-- sgl.query(name: ModOfMixedWidths, command: many)
SELECT mod(id, width) AS remainder FROM labels;

-- sgl.query(name: DescriptionByBigintOid, command: many)
SELECT obj_description(id) AS description FROM labels;
