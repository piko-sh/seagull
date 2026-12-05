CREATE TABLE settings (id INTEGER PRIMARY KEY, doc JSONB NOT NULL, label STRING NOT NULL, blob_doc BLOB);
CREATE TABLE ledger (id INTEGER PRIMARY KEY, amount INTEGER NOT NULL, parts INTEGER NOT NULL, category TEXT NOT NULL, dir TEXT NOT NULL);

INSERT INTO settings VALUES (1, '{"a":1}', 'hello', CAST('{"a":"text in a blob"}' AS BLOB)), (2, '{"a":[2]}', '012', jsonb('{"a":2}'));
INSERT INTO ledger VALUES (1, 7, 0, 'tools', 'hammers'), (2, 9, 2, 'tools', 'saws'), (3, 5, 5, 'garden', 'hoses');
PRAGMA user_version = 4;
