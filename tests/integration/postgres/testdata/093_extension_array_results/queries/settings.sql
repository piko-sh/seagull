-- sgl.query(name: ReadAttributes, command: many)
SELECT id, show_trgm(label) AS grams, akeys(attributes) AS attribute_keys, avals(attributes) AS attribute_values,
    hstore_to_array(attributes) AS flattened, hstore_to_matrix(attributes) AS pairs
FROM settings
ORDER BY id;

-- sgl.query(name: ReadValues, command: many)
SELECT svals(attributes) AS attribute_value FROM settings WHERE id = 2;
