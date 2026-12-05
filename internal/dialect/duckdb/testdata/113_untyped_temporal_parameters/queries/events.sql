-- sgl.query(name: TruncateParameter, command: one)
SELECT date_trunc('day', $1) AS truncated;

-- sgl.query(name: CompareTruncated, command: many)
SELECT id FROM events WHERE date_trunc('day', happened) = date_trunc('day', $1);

-- sgl.query(name: PartOfParameter, command: one)
SELECT date_part('year', $1) AS part;

-- sgl.query(name: LastDayOfParameter, command: one)
SELECT last_day($1) AS last;

-- sgl.query(name: BucketParameter, command: one)
SELECT time_bucket(INTERVAL '1 day', $1) AS bucket;

-- sgl.query(name: TruncateColumn, command: many)
SELECT date_trunc('day', happened) AS a, date_trunc('day', zoned) AS b, date_trunc('day', day) AS c FROM events;
