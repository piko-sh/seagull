CREATE TABLE goods (id INTEGER PRIMARY KEY, label TEXT);
CREATE TABLE things (id INTEGER PRIMARY KEY, label TEXT);
CREATE VIEW named_like_goods AS WITH goods AS (SELECT id, label FROM things) SELECT id, label FROM goods;
CREATE VIEW nested_like_goods AS WITH goods AS (SELECT id, label FROM things) SELECT id, label FROM (SELECT id, label FROM goods) AS inner_goods;
CREATE VIEW main_goods AS SELECT id, label FROM goods;
DROP TABLE goods;
