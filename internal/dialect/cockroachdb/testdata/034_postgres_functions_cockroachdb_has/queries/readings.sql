-- sgl.query(name: Numbers, command: many)
SELECT
    id,
    scale(amount) AS amount_scale,
    min_scale(amount) AS amount_min_scale,
    trim_scale(amount) AS trimmed,
    log10(ratio) AS ratio_log,
    log10(amount) AS amount_log,
    factorial(id) AS id_factorial,
    gcd(small, small) AS small_gcd,
    lcm(id, id) AS id_lcm,
    gcd(amount, amount) AS amount_gcd
FROM readings;

-- sgl.query(name: Texts, command: many)
SELECT
    id,
    to_date(day_text, 'YYYY-MM-DD') AS day,
    to_number(day_text, '9999') AS number,
    pg_size_pretty(id) AS pretty,
    pg_size_bytes(day_text) AS bytes
FROM readings;

-- sgl.query(name: Paths, command: many)
SELECT
    id,
    jsonb_path_exists(doc, '$.a') AS has_a,
    jsonb_path_match(doc, '$.a == 1') AS a_is_one,
    jsonb_path_query_first(doc, '$.a') AS first_a,
    jsonb_path_query_array(doc, '$.a') AS every_a
FROM readings;

-- sgl.query(name: PathRows, command: many)
SELECT value FROM readings, jsonb_path_query(doc, '$.items[*]') AS value;

-- sgl.query(name: Aggregates, command: one)
SELECT any_value(id) AS some_id, bit_xor(id) AS id_bits, pg_database_size('app') AS database_bytes FROM readings;

-- sgl.query(name: TryLock, command: one)
SELECT pg_try_advisory_xact_lock($1) AS locked;

-- sgl.query(name: TableSize, command: one)
SELECT pg_table_size('readings') AS table_bytes;
