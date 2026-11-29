-- sgl.query(name: Logarithms, command: many)
SELECT id, log10(total) AS log_total, ln(small) AS ln_small, show_trgm(label) AS grams, length(label) AS characters,
    extract(year FROM taken) AS taken_year, div(total, 3) AS whole_quotient
FROM readings
ORDER BY id;

-- sgl.query(name: Aggregates, command: one)
SELECT bit_xor(total) AS xor_total, bit_or(small) AS or_small, sum(small) AS sum_small, sum(narrow) AS sum_narrow
FROM readings;
