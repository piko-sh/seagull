-- sgl.query(name: TeamMedians, command: many)
SELECT id, MEDIAN(points) OVER (PARTITION BY team) AS middle FROM scores;

-- sgl.query(name: TeamPercentiles, command: many)
SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY points) OVER (PARTITION BY team) AS middle FROM scores;

-- sgl.query(name: LastArgument, command: many)
SELECT id, LAST_VALUE(points) AS latest FROM scores;

-- sgl.query(name: MedianWithoutWindow, command: many)
SELECT team, MEDIAN(points) AS middle FROM scores GROUP BY team;

-- sgl.query(name: PercentileWithoutWindow, command: many)
SELECT PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY points) AS middle FROM scores;

-- sgl.query(name: DiscretePercentileWithoutWindow, command: many)
SELECT PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY points) AS middle FROM scores;

-- sgl.query(name: PreviousWithoutWindow, command: many)
SELECT id, LAG(points) AS previous FROM scores;
