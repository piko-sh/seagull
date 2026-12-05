-- sgl.query(name: BookCount, command: one)
SELECT count() AS total, (SELECT count() FROM authors) AS authors, groupArray(id) AS ids FROM books;

-- sgl.query(name: CountPagination, command: one)
SELECT (SELECT count() FROM books WHERE id < 0 LIMIT 1) AS kept,
       (SELECT count() FROM books LIMIT 0) AS empty_limit,
       (SELECT count() FROM books LIMIT 1 OFFSET 1) AS skipped;

-- sgl.query(name: AggregateFrames, command: many)
SELECT min(id) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND CURRENT ROW) AS least_id,
       max(id) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND 1 PRECEDING) AS previous_id FROM books;

-- sgl.query(name: CommaPagination, command: one)
SELECT (SELECT count() LIMIT 0, 1) AS kept, (SELECT count() LIMIT 1, 1) AS skipped;
