ALTER TABLE items ADD COLUMN amount INTEGER;
CREATE VIEW item_amounts AS SELECT id, amount FROM items;
