-- sgl.query(name: LocalFiles, command: many)
SELECT id, _path, _file, _size, _time, _table FROM local_rows;

-- sgl.query(name: RemoteFiles, command: many)
SELECT id, _path, _file FROM remote_rows;

-- sgl.query(name: BucketFiles, command: many)
SELECT id, _path, _size FROM bucket_rows;
