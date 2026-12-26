-- sgl.query(AddFile, exec)
INSERT INTO files (ready, id, done, name, content) VALUES (?, ?, ?, ?, ?);

-- sgl.query(ListFiles, many)
SELECT ready, id, done, name, content FROM files ORDER BY id;
