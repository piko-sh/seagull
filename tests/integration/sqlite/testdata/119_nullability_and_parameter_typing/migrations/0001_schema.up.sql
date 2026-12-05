CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER, title TEXT NOT NULL, price INTEGER, published TEXT NOT NULL);

INSERT INTO authors VALUES (1, 'Agatha'), (2, 'Dorothy'), (3, 'Ngaio');
INSERT INTO books VALUES (1, 1, 'Nemesis', 12, '2020-01-01'), (2, 2, 'Gaudy Night', NULL, '2021-01-01'), (3, NULL, 'Anonymous', 9, '2022-01-01');
