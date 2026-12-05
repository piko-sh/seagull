-- sgl.query(name: AddBoundNumber, command: one)
SELECT CAST(4 AS INTEGER) + ? AS value;

-- sgl.query(name: DivideByBoundNumber, command: one)
SELECT CAST(4 AS INTEGER) / ? AS value;
