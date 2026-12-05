CREATE TABLE posts (id INTEGER PRIMARY KEY, slug TEXT UNIQUE, author INTEGER NOT NULL, body TEXT);
CREATE INDEX posts_by_author ON posts (author);
CREATE TABLE tags (id INTEGER PRIMARY KEY, label TEXT NOT NULL);
CREATE INDEX tags_by_label ON tags (label);
CREATE VIEW recent_posts AS SELECT id, author FROM posts;
