-- sgl.query(name: ReadingSpread, command: one)
SELECT stddev(id) AS id_spread, stddev(amount) AS amount_spread, variance(id) AS id_variance, var_pop(amount) AS amount_variance FROM readings;

-- sgl.query(name: ReadingRatios, command: many)
SELECT approximate / 2 AS halved, approximate / amount AS per_amount, approximate / precise AS per_precise, id / 2 AS halved_id, amount / 2 AS halved_amount FROM readings;
