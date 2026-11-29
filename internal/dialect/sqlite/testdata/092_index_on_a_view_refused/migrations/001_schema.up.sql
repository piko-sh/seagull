CREATE TABLE orders (id INTEGER PRIMARY KEY, total INTEGER NOT NULL);

CREATE VIEW order_totals AS SELECT id, total FROM orders;

CREATE INDEX idx_order_totals ON order_totals (id);
