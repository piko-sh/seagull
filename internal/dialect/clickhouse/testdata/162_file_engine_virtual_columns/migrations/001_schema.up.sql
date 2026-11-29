CREATE TABLE local_rows (id Int64) ENGINE = File(CSV);
CREATE TABLE remote_rows (id Int64) ENGINE = URL('http://127.0.0.1:1/rows.csv', CSV);
CREATE TABLE bucket_rows (id Int64) ENGINE = S3('http://127.0.0.1:1/bucket1/rows.csv', NOSIGN, 'CSV');
