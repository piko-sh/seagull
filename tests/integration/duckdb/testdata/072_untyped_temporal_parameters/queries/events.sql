-- sgl.query(name: TruncateParameter, command: one)
SELECT date_trunc('day', $1) AS truncated;

-- sgl.query(name: SameDay, command: many)
SELECT id FROM events WHERE date_trunc('day', happened) = date_trunc('day', $1) ORDER BY id;
