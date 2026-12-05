-- sgl.query(name: Fallbacks, command: many)
SELECT nullif(id, total) AS id_unless_total, ifnull(id, total) AS id_or_total, ifnull(spare, total) AS spare_or_total,
    ifnull(spare, spare) AS spare_or_spare
FROM readings;

-- sgl.query(name: Rounding, command: many)
SELECT round_even(amount, 0) AS even_amount, roundbankers(ratio, 1) AS banker_ratio, round_even(id, 0) AS even_id
FROM readings;

-- sgl.query(name: Arrays, command: many)
SELECT json_keys(document) AS document_keys, string_to_array(label, ',') AS parts FROM readings;
