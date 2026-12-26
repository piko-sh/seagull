-- sgl.query(ListPointers, many)
-- sgl.column(payload, go_type: "[]byte")
SELECT jobs.id, (SELECT payloads.payload FROM payloads WHERE payloads.job_id = jobs.id) AS payload
FROM jobs ORDER BY jobs.id;

-- sgl.query(ListNulls, many)
-- sgl.column(payload, go_type: "database/sql.Null[[]byte]", nullable: false)
SELECT jobs.id, (SELECT payloads.payload FROM payloads WHERE payloads.job_id = jobs.id) AS payload
FROM jobs ORDER BY jobs.id;

-- sgl.query(StreamJobs, stream)
SELECT jobs.id, jobs.note, (SELECT payloads.payload FROM payloads WHERE payloads.job_id = jobs.id) AS payload
FROM jobs ORDER BY jobs.id;
