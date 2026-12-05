-- sgl.query(name: Similar, command: many)
SELECT levenshtein(device, 'sensor') AS distance FROM readings;

-- sgl.query(name: RepeatByCount, command: many)
SELECT repeat(device, count(*)) AS banner FROM readings GROUP BY device;

-- sgl.query(name: OrderByAliasInExpression, command: many)
SELECT value * 2 AS doubled FROM readings ORDER BY doubled + 1;
