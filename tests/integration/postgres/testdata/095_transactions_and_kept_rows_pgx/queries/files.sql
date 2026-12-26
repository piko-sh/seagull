-- sgl.query(AddFile, exec)
INSERT INTO files (id, name, content) VALUES ($1, $2, $3);

-- sgl.query(StreamFiles, stream)
SELECT id, name, content FROM files ORDER BY id;
