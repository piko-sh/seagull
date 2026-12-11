-- sgl.query(name: ListJobsByOptionalStatuses, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE :statuses IS NULL OR status IN (:statuses)
ORDER BY id;

-- sgl.query(name: ListJobsWhenStatusesPresent, command: many)
-- :statuses as sgl.param(kind: slice)
SELECT id, status FROM jobs
WHERE (:statuses) IS NOT NULL AND status NOT IN (:statuses)
ORDER BY id;
