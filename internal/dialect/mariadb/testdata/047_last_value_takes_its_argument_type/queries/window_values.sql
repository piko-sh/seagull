-- sgl.query(LastValues, many)
SELECT i.id,
       LAST_VALUE(i.score) OVER (PARTITION BY i.category ORDER BY i.id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS last_score,
       LAST_VALUE(i.note) OVER (ORDER BY i.id) AS last_note
FROM items i;
