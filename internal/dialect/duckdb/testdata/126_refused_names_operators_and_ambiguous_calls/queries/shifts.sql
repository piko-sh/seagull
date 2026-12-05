-- sgl.query(name: QualifiedAt, command: many)
SELECT shifts.at, stamp.at AS stamped FROM shifts;

-- sgl.query(name: TimeDifference, command: many)
SELECT ends - starts AS length FROM shifts;

-- sgl.query(name: TimeMovedByAnInterval, command: many)
SELECT starts + INTERVAL 1 HOUR AS later, worked + starts AS began FROM shifts;

-- sgl.query(name: YearOfAString, command: one)
SELECT year('2024-01-01') AS y;

-- sgl.query(name: YearOfADate, command: one)
SELECT year(DATE '2024-01-01') AS y, year(INTERVAL 2 YEAR) AS years;

-- sgl.query(name: SumOfAnAlias, command: many)
SELECT hours AS h, sum(h) AS total FROM shifts GROUP BY hours;
