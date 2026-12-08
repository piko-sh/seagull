-- sgl.query(CopyItemsInRange, exec)
CREATE TABLE items_in_range AS SELECT id, label FROM items WHERE price BETWEEN :min_price AND :max_price;
