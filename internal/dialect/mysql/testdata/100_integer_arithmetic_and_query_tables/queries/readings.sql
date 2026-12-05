-- sgl.query(name: ReadingArithmetic, command: many)
SELECT
    small + small AS doubled,
    small * small AS squared,
    counter + counter AS counters,
    ABS(small) AS magnitude,
    ABS(counter) AS unsigned_magnitude,
    CEIL(amount) AS rounded_amount,
    FLOOR(price) AS rounded_price,
    (level > 0) + 1 AS flag_plus_one,
    ISNULL(level) + ISNULL(id) AS null_count,
    COALESCE(level > 0, 2) AS flag_or_two
FROM readings;

-- sgl.query(name: ShiftedDates, command: many)
SELECT
    DATE_ADD(taken_on, INTERVAL 1 DAY) AS next_day,
    DATE_SUB(taken_on, INTERVAL 1 MONTH) AS previous_month,
    ADDDATE(taken_on, 7) AS next_week,
    DATE_ADD(taken_on, INTERVAL 1 HOUR) AS next_hour,
    taken_on + INTERVAL 1 YEAR AS next_year,
    taken_on + INTERVAL 90 MINUTE AS later
FROM readings;

-- sgl.query(name: ReadingCopies, command: many)
SELECT id, small, level, one, level_or_zero, label, next_level FROM reading_copies;
