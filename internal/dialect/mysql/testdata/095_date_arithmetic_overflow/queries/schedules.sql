-- sgl.query(name: ShiftSchedules, command: many)
SELECT
    DATE_ADD(due_on, INTERVAL 1 DAY) AS added_day,
    DATE_SUB(due_on, INTERVAL span_days DAY) AS subtracted_days,
    ADDDATE(due_on, INTERVAL 1 MONTH) AS added_month,
    ADDDATE(due_on, 1) AS added_days,
    SUBDATE(due_at, 1) AS subtracted_day,
    TIMESTAMPADD(SECOND, 1, due_at) AS stamped_second,
    DATE_ADD(opens, INTERVAL 1 HOUR) AS added_hour,
    ADDTIME(opens, opens) AS added_time,
    SUBTIME(due_at, opens) AS subtracted_time
FROM schedules;

-- sgl.query(name: ShiftByInterval, command: many)
SELECT
    due_on + INTERVAL 1 DAY AS plus_interval,
    INTERVAL 1 DAY + due_on AS interval_plus,
    due_at - INTERVAL 1 SECOND AS minus_interval,
    opens + INTERVAL 1 HOUR AS time_plus,
    '2024-01-01' + INTERVAL 1 DAY AS text_plus,
    span_days + INTERVAL 1 DAY AS number_plus,
    ? + INTERVAL 1 DAY AS parameter_plus
FROM schedules;

-- sgl.query(name: ReadDayNumbers, command: many)
SELECT
    FROM_DAYS(span_days) AS from_days,
    TIMEDIFF(opens, opens) AS time_difference,
    TIMEDIFF(due_at, opens) AS mixed_difference,
    TIMEDIFF(due_at, due_on) AS date_difference,
    LAST_DAY(due_on) AS last_day
FROM schedules;
