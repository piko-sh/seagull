-- sgl.query(name: ShiftSchedules, command: many)
SELECT
    id,
    DATE_ADD(due_on, INTERVAL 1 DAY) AS added_day,
    TIMESTAMPADD(SECOND, 1, due_at) AS stamped_second,
    due_on + INTERVAL 1 DAY AS plus_interval,
    due_at - INTERVAL -1 SECOND AS minus_interval,
    DATE_ADD(opens, INTERVAL 1 HOUR) AS added_hour,
    ADDTIME(due_at, opens) AS added_time
FROM schedules
ORDER BY id;
