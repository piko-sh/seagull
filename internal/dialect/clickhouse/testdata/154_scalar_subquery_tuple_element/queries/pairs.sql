-- sgl.query(FirstNameScalar, one)
SELECT (SELECT p.1 FROM pairs LIMIT 1) AS first_name;

-- sgl.query(FirstNameDerived, many)
SELECT first_name FROM (SELECT p.1 AS first_name FROM pairs LIMIT 1);
