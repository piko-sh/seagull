-- sgl.query(name: RoundedSizes, command: many)
SELECT
    CEIL(length) AS length_up,
    FLOOR(crew) AS crew_down,
    CEILING(beam) AS beam_up,
    IF(length > 10, 'long', 'short') AS size,
    IF(length > 10, berth, 0) AS long_berth,
    IF(berth > 0, length, id) AS berthed_size
FROM boats;

-- sgl.query(name: Summaries, command: many)
SELECT * FROM boat_summaries;

-- sgl.query(name: NextDates, command: many)
SELECT
    TIMESTAMPADD(DAY, 1, DATE(launched)) AS next_day,
    TIMESTAMPADD(SQL_TSI_MONTH, 1, DATE(launched)) AS next_month,
    TIMESTAMPADD(HOUR, 1, DATE(launched)) AS next_hour
FROM boats;
