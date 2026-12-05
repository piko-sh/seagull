-- sgl.query(name: Neighbours, command: many)
SELECT
    id,
    LAG(value) OVER (ORDER BY id) AS previous_value,
    lead(value, 1, -1) OVER (ORDER BY id) AS next_value,
    lag(spare) OVER (ORDER BY id) AS previous_spare
FROM readings
ORDER BY id;
