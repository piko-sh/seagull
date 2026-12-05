CREATE TABLE authors (id int PRIMARY KEY, handle text UNIQUE);
CREATE TABLE posts (id int PRIMARY KEY, author_handle text REFERENCES authors (handle), author_id int REFERENCES authors);
CREATE TABLE comments (id int PRIMARY KEY, parent_id int REFERENCES comments (id));
ALTER TABLE authors DROP COLUMN handle;
ALTER TABLE authors DROP COLUMN id RESTRICT;
ALTER TABLE comments DROP COLUMN id;
ALTER TABLE comments DROP COLUMN parent_id;
