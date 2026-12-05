CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL);
CREATE TABLE books (id INTEGER PRIMARY KEY, author_id INTEGER NOT NULL REFERENCES authors (id), title TEXT NOT NULL, price INTEGER);

INSERT INTO authors VALUES (1, 'Agatha'), (2, 'Dorothy');
INSERT INTO books VALUES (1, 1, 'The Murder at the Vicarage', 12), (2, 1, 'Nemesis', NULL), (3, 2, 'Gaudy Night', 9);
