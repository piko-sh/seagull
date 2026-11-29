CREATE TABLE things (
  id INTEGER PRIMARY KEY,
  flag TEXT NOT NULL,
  doc TEXT NOT NULL,
  label TEXT NOT NULL,
  amount TEXT NOT NULL
);

INSERT INTO things (id, flag, doc, label, amount) VALUES (1, 'true', '{"a":1}', '12abc', '2.5');
