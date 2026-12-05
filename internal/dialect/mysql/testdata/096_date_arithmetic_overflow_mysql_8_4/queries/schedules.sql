-- sgl.query(name: ShiftSchedules, command: many)
SELECT
    DATE_ADD(due_on, INTERVAL 1 DAY) AS added_day,
    due_on + INTERVAL 1 DAY AS plus_interval,
    ADDTIME(opens, opens) AS added_time,
    SUBTIME(opens, '01:00:00') AS subtracted_text,
    ADDTIME(due_at, opens) AS added_datetime,
    FROM_DAYS(span_days) AS from_days,
    TIMEDIFF(due_at, due_on) AS date_difference
FROM schedules;
