-- sgl.query(CopyItemsInRange, exec)
CREATE TABLE items_in_range AS SELECT id, label FROM items WHERE price BETWEEN ? AND ?;

-- sgl.query(ListItems, many)
TABLE items ORDER BY id;

-- sgl.query(ArchiveItems, exec)
INSERT INTO items_archive TABLE items;
