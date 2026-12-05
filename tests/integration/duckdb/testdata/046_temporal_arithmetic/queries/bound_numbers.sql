-- sgl.query(name: AddBoundNumber, command: one)
SELECT CAST(4 AS INTEGER) + ? AS value;

-- sgl.query(name: DivideByBoundNumber, command: one)
SELECT CAST(4 AS INTEGER) / ? AS value;

-- sgl.query(name: ScaleBoundSum, command: one)
SELECT CAST(4 AS DOUBLE) * ($1 + $1) AS value;

-- sgl.query(name: DivideBoundValue, command: one)
SELECT ? / CAST(4 AS DOUBLE) AS value;
