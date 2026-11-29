-- sgl.query(name: OrderByBareAlias, command: many)
SELECT total * 2 AS doubled FROM orders ORDER BY doubled DESC;

-- sgl.query(name: OrderByAliasInExpression, command: many)
SELECT total * 2 AS doubled FROM orders ORDER BY doubled + 1;

-- sgl.query(name: OrderByAliasInFunction, command: many)
SELECT total * 2 AS doubled FROM orders ORDER BY abs(doubled);

-- sgl.query(name: GroupByBareAlias, command: many)
SELECT date_trunc('month', placed) AS month, count(*) AS placed_count FROM orders GROUP BY month;

-- sgl.query(name: GroupByAliasInExpression, command: many)
SELECT extract(year FROM placed) AS year, count(*) AS placed_count FROM orders GROUP BY year + 1;

-- sgl.query(name: OrderByColumnInExpression, command: many)
SELECT customer AS total FROM orders ORDER BY total + 1;

-- sgl.query(name: GroupByAliasInRollup, command: many)
SELECT customer AS buyer, count(*) AS placed_count FROM orders GROUP BY ROLLUP (buyer);

-- sgl.query(name: OrderByCollatedAlias, command: many)
SELECT customer AS buyer FROM orders ORDER BY buyer COLLATE "C";

-- sgl.query(name: OrderByCollatedColumn, command: many)
SELECT upper(customer) AS customer FROM orders ORDER BY customer COLLATE pg_catalog."C";

-- sgl.query(name: CollatedValues, command: many)
SELECT customer COLLATE pg_catalog."C", lower(customer) COLLATE "C", nullif(customer, '') COLLATE "C" AS optional_buyer
FROM orders WHERE $1 = customer COLLATE "C";
