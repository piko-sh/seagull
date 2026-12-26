-- sgl.query(name: VisitsSince, command: many)
SELECT id FROM visits_since($1) ORDER BY id;

-- sgl.query(name: VisitsBy, command: many)
SELECT id FROM visits_by($1, most := $2) ORDER BY id;

-- sgl.query(name: VisitsOf, command: many)
SELECT id FROM visits WHERE visitor = $1 ORDER BY id LIMIT $2 + 0;

-- sgl.query(name: VisitsMatching, command: many)
SELECT id FROM visits WHERE visitor IS NOT DISTINCT FROM $1 ORDER BY id;

-- sgl.query(name: VisitsAndBookings, command: many)
WITH everything AS (
    SELECT id FROM visits
    UNION ALL
    SELECT id FROM bookings WHERE guest = $1
)
SELECT id FROM everything ORDER BY id;
