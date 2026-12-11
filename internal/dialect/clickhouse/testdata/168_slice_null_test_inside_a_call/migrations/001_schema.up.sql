CREATE TABLE jobs (
	id Int64,
	status String,
	queue String
) ENGINE = MergeTree ORDER BY id;
