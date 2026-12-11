-- sgl.query(name: ListJobsWithStatusesInACall, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE coalesce(:statuses) IS NULL OR status IN (:statuses)
ORDER BY id;
