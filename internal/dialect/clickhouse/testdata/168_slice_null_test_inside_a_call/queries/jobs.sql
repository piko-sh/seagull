-- sgl.query(name: ListJobsWithStatusesInACall, command: many)
-- {statuses:String} as sgl.param(statuses, kind: slice)
SELECT id, status FROM jobs
WHERE lower({statuses:String}) IS NULL OR status IN ({statuses:String})
ORDER BY id;
