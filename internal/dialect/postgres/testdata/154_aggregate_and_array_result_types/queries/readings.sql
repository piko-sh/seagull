-- sgl.query(name: BitAggregates, command: one)
SELECT bit_xor(total) AS xor_total, bit_and(count) AS and_count, bit_or(small) AS or_small, bit_xor(flags) AS xor_flags
FROM readings;

-- sgl.query(name: Deviations, command: one)
SELECT stddev(ratio) AS deviation, stddev_pop(narrow) AS population_deviation, variance(count) AS spread,
    var_samp(amount) AS sample_spread, sum(narrow) AS sum_narrow, sum(ratio) AS sum_ratio
FROM readings;

-- sgl.query(name: Texts, command: many)
SELECT string_to_array(label, ',') AS parts, string_to_array(label, ',', '') AS parts_with_nulls,
    to_char(ratio, '999D99') AS formatted
FROM readings;
