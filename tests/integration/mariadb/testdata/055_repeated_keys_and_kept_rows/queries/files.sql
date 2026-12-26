-- sgl.query(SaveFiles, batch)
INSERT INTO files (id, name, content) VALUES (?, ?, ?)
ON DUPLICATE KEY UPDATE name = CONCAT(name, '+', VALUES(name)), content = VALUES(content);

-- sgl.query(AddFiles, batch, complete: true)
INSERT INTO files (id, name, content) VALUES (?, ?, ?);

-- sgl.query(StreamFiles, stream)
SELECT id, name, content FROM files ORDER BY id;
