-- sgl.query(CopyItemsInRange, exec)
CREATE TABLE items_in_range AS SELECT id, label FROM items WHERE price BETWEEN $1 AND $2;
