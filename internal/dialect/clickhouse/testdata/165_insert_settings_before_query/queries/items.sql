-- sgl.query(ArchiveDearItems, exec)
INSERT INTO items_archive SETTINGS async_insert = 1 SELECT id, label, price FROM items WHERE price > {min_price:Int32};
