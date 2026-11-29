-- sgl.query(name: ByAuthor, command: many)
SELECT id FROM posts INDEXED BY posts_by_author WHERE author = ?;

-- sgl.query(name: ByAuthorInCapitals, command: many)
SELECT p.id FROM main.posts AS p INDEXED BY POSTS_BY_AUTHOR JOIN tags NOT INDEXED ON tags.id = p.author;

-- sgl.query(name: BySlugConstraint, command: many)
SELECT id FROM posts INDEXED BY sqlite_autoindex_posts_1 WHERE slug = ?;

-- sgl.query(name: ByMissing, command: many)
SELECT id FROM posts INDEXED BY posts_by_missing WHERE author = ?;

-- sgl.query(name: ByOtherTablesIndex, command: many)
SELECT id FROM posts INDEXED BY tags_by_label;

-- sgl.query(name: ViewIndexed, command: many)
SELECT id FROM recent_posts INDEXED BY posts_by_author;

-- sgl.query(name: CommonTableIndexed, command: many)
WITH chosen AS (SELECT id FROM posts) SELECT id FROM chosen INDEXED BY posts_by_author;

-- sgl.query(name: UpdateMissing, command: exec)
UPDATE posts INDEXED BY posts_by_missing SET body = ? WHERE author = ?;

-- sgl.query(name: DeleteMissing, command: exec)
DELETE FROM posts INDEXED BY posts_by_missing WHERE author = ?;

-- sgl.query(name: JoinedMissing, command: many)
SELECT p.id FROM posts p JOIN tags t INDEXED BY tags_missing ON t.id = p.author;
