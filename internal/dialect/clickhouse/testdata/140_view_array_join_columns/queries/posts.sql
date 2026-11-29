-- sgl.query(name: ListPostTags, command: many)
SELECT id, tag FROM post_tags;

-- sgl.query(name: ListPostTagsFromTable, command: many)
SELECT id, tag FROM posts ARRAY JOIN tags AS tag;
