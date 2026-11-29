-- sgl.query(ScaledReadings, many)
SELECT abs($1) AS scaled FROM readings WHERE id = ANY($2);
