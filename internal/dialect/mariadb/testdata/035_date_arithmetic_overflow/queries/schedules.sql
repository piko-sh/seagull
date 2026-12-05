-- sgl.query(name: ShiftSchedules, command: many)
SELECT
    DATE_ADD(due_on, INTERVAL 1 DAY) AS added_day,
    DATE_SUB(due_on, INTERVAL span_days DAY) AS subtracted_days,
    TIMESTAMPADD(SECOND, 1, due_at) AS stamped_second,
    DATE_ADD(opens, INTERVAL 1 HOUR) AS added_hour,
    ADDTIME(opens, opens) AS added_time,
    ADDTIME(due_at, opens) AS added_datetime,
    due_on + INTERVAL 1 DAY AS plus_interval,
    due_at - INTERVAL 1 SECOND AS minus_interval,
    ? + INTERVAL 1 DAY AS parameter_plus,
    FROM_DAYS(span_days) AS from_days,
    TIMEDIFF(opens, opens) AS time_difference,
    TIMEDIFF(due_at, due_on) AS date_difference
FROM schedules;
