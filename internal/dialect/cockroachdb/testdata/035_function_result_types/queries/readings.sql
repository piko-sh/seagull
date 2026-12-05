-- sgl.query(name: Logarithms, command: many)
SELECT log10(total) AS log_total, log10(count) AS log_count, ln(small) AS ln_small, log(total) AS log_default,
    log(2, total) AS log_base, log(2.0::FLOAT8, ratio) AS log_float, log10(ratio) AS log_ratio
FROM readings;

-- sgl.query(name: Trigrams, command: many)
SELECT show_trgm(label) AS grams, similarity(label, 'word') AS score FROM readings;

-- sgl.query(name: BitAggregates, command: one)
SELECT bit_xor(total) AS xor_total, bit_and(count) AS and_count, bit_or(small) AS or_small, bit_xor(flags) AS xor_flags
FROM readings;

-- sgl.query(name: Sums, command: one)
SELECT sum(small) AS sum_small, sum(count) AS sum_count, sum(total) AS sum_total, sum(narrow) AS sum_narrow,
    sum(amount) AS sum_amount, stddev(ratio) AS deviation, variance(count) AS spread
FROM readings;

-- sgl.query(name: Lengths, command: many)
SELECT length(label) AS characters, octet_length(label) AS octets, strpos(label, 'a') AS found,
    width_bucket(count, 0, 100, 10) AS bucket, string_to_array(label, ',') AS parts,
    extract(year FROM taken) AS taken_year, date_part('month', taken) AS taken_month,
    div(total, 3) AS whole_quotient, div(ratio, 2.0::FLOAT8) AS float_quotient, scale(amount) AS digits
FROM readings;
